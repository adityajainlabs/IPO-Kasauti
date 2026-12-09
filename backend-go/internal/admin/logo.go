package admin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
)

const (
	// LogoBucket: Storage ka public bucket (migration 20261216000000).
	LogoBucket = "ipo-logos"
	// MaxLogoBytes: 500 KB (bucket ki file_size_limit bhi yahi).
	MaxLogoBytes = 500 * 1024
	// MaxWebsiteLen: admin_audit_log ke value column ki had.
	MaxWebsiteLen = 200
)

// LogoStore: Storage me file rakhta hai aur public URL lautata hai (internal/storage.Client).
type LogoStore interface {
	Put(ctx context.Context, bucket, key, contentType string, body []byte) (publicURL string, err error)
}

var svgBad = regexp.MustCompile(`<script|<foreignobject|<iframe|<embed|<object|<!entity|javascript:|[\s"'/]on[a-z]+\s*=`)

// LogoKind: Content-Type aur file ke shuruaati bytes dono se kism. ok false = yeh us kism ki file nahi.
// SVG me script, event handler ya bahari cheez embed karne wala tag ho to bhi false.
func LogoKind(contentType string, body []byte) (mimeType, ext string, ok bool) {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", "", false
	}
	switch mt {
	case "image/png":
		return mt, "png", bytes.HasPrefix(body, []byte("\x89PNG\r\n\x1a\n"))
	case "image/jpeg":
		return mt, "jpg", bytes.HasPrefix(body, []byte{0xFF, 0xD8, 0xFF})
	case "image/webp":
		return mt, "webp", len(body) > 12 && string(body[:4]) == "RIFF" && string(body[8:12]) == "WEBP"
	case "image/svg+xml":
		if !utf8.Valid(body) {
			return mt, "svg", false
		}
		low := strings.ToLower(string(body))
		return mt, "svg", strings.Contains(low, "<svg") && !svgBad.MatchString(low)
	}
	return "", "", false
}

// LogoTypeAllowed: Content-Type chaar me se ek hai (body dekhe bina).
func LogoTypeAllowed(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mt == "image/png" || mt == "image/jpeg" || mt == "image/webp" || mt == "image/svg+xml")
}

// NormaliseWebsite: sirf https, host me dot, bina user/password ke, 200 tak.
func NormaliseWebsite(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxWebsiteLen || strings.ContainsAny(raw, " \t\r\n<>\"") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		!strings.Contains(u.Hostname(), ".") || strings.HasPrefix(u.Hostname(), ".") || strings.HasSuffix(u.Hostname(), ".") {
		return "", false
	}
	u.Host = strings.ToLower(u.Host)
	out := u.String()
	return out, len(out) <= MaxWebsiteLen
}

// BrandingView: PUT /admin/ipos/{id}/logo aur /website ka jawab.
type BrandingView struct {
	IPOID          string  `json:"ipo_id" format:"uuid"`
	LogoURL        *string `json:"logo_url,omitempty" doc:"Sirf logo upload ke jawab me"`
	CompanyWebsite *string `json:"company_website,omitempty" doc:"Sirf website ke jawab me; hatane par field nahi aata"`
	Changed        bool    `json:"changed" doc:"false = pehle se yahi tha, kuch nahi badla"`
}

type brandingOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[BrandingView]
}

type putLogoInput struct {
	ID          string `path:"id" doc:"IPO id (ipo_public)"`
	ContentType string `header:"Content-Type" doc:"image/png, image/jpeg, image/webp ya image/svg+xml"`
	RawBody     []byte `contentType:"image/png"`
}

type websiteBody struct {
	CompanyWebsite *string `json:"company_website" required:"true" nullable:"true" doc:"https://... (200 tak), ya null = hatao"`
}

type putWebsiteInput struct {
	ID   string `path:"id" doc:"IPO id (ipo_public)"`
	Body websiteBody
}

func invalid(field, code string) error {
	return apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
		[]apply.FieldError{{Field: field, Code: code}})
}

func registerBranding(g huma.API, service func() (*Service, error)) {
	huma.Register(g, huma.Operation{
		OperationID: "admin-put-ipo-logo", Method: http.MethodPut, Path: "/ipos/{id}/logo",
		Summary: "Upload an IPO's logo",
		Description: "Body = file ke bytes (multipart nahi), Content-Type = file ki kism. PNG, JPG, WebP ya SVG, " +
			"500 KB tak. File Storage ke public bucket me jaati hai aur uska URL ipo_public.logo_url banta hai.",
		MaxBodyBytes: MaxLogoBytes,
		Errors: []int{http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType,
			http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *putLogoInput) (*brandingOutput, error) {
		s, err := service()
		if err != nil {
			return nil, err
		}
		id := strings.ToLower(strings.TrimSpace(in.ID))
		if !uuidRe.MatchString(id) {
			return nil, apierr.NotFound("IPO not found.")
		}
		if !LogoTypeAllowed(in.ContentType) {
			return nil, apierr.New(http.StatusUnsupportedMediaType, "unsupported_media_type",
				"Logo must be PNG, JPG, WebP or SVG.", nil)
		}
		mt, ext, ok := LogoKind(in.ContentType, in.RawBody)
		if !ok {
			return nil, invalid("logo", "invalid_image")
		}
		if s.Logos == nil {
			return nil, apierr.New(http.StatusServiceUnavailable, "logo_storage_not_configured",
				"Logo storage is not configured.", nil)
		}
		sum := sha256.Sum256(in.RawBody)
		key := id + "/" + hex.EncodeToString(sum[:6]) + "." + ext
		logoURL, err := s.Logos.Put(ctx, LogoBucket, key, mt, in.RawBody)
		if err != nil {
			// err me URL/secret nahi hota (storage package), phir bhi sirf kism/status log.
			s.log().ErrorContext(ctx, "logo upload failed", "ipo_id", id, "error", err.Error())
			return nil, apierr.New(http.StatusServiceUnavailable, "logo_storage_unavailable",
				"Logo storage is unavailable. Try again.", nil)
		}
		u, _ := auth.FromContext(ctx)
		changed, err := s.Store.SetLogo(ctx, id, logoURL, u.Email)
		if errors.Is(err, ErrNotFound) {
			return nil, apierr.NotFound("IPO not found.")
		}
		if err != nil {
			return nil, s.dbErr(ctx, "set logo", err)
		}
		if changed {
			s.log().InfoContext(ctx, "ipo logo changed", "ipo_id", id, "admin", auth.MaskEmail(u.Email),
				"type", mt, "bytes", len(in.RawBody))
		}
		return &brandingOutput{CacheControl: noStore, Body: apierr.Envelope[BrandingView]{
			Data: BrandingView{IPOID: id, LogoURL: &logoURL, Changed: changed}}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "admin-put-ipo-website", Method: http.MethodPut, Path: "/ipos/{id}/website",
		Summary:      "Set (or clear) an IPO's company website",
		Description:  "Sirf admin ke liye; public API me nahi jaati.",
		MaxBodyBytes: 1024,
		Errors:       []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *putWebsiteInput) (*brandingOutput, error) {
		s, err := service()
		if err != nil {
			return nil, err
		}
		id := strings.ToLower(strings.TrimSpace(in.ID))
		if !uuidRe.MatchString(id) {
			return nil, apierr.NotFound("IPO not found.")
		}
		var site *string
		if in.Body.CompanyWebsite != nil {
			v, ok := NormaliseWebsite(*in.Body.CompanyWebsite)
			if !ok {
				return nil, invalid("company_website", "invalid_website")
			}
			site = &v
		}
		u, _ := auth.FromContext(ctx)
		changed, err := s.Store.SetWebsite(ctx, id, site, u.Email)
		if errors.Is(err, ErrNotFound) {
			return nil, apierr.NotFound("IPO not found.")
		}
		if err != nil {
			return nil, s.dbErr(ctx, "set website", err)
		}
		if changed {
			s.log().InfoContext(ctx, "ipo website changed", "ipo_id", id, "admin", auth.MaskEmail(u.Email), "cleared", site == nil)
		}
		return &brandingOutput{CacheControl: noStore, Body: apierr.Envelope[BrandingView]{
			Data: BrandingView{IPOID: id, CompanyWebsite: site, Changed: changed}}}, nil
	})
}
