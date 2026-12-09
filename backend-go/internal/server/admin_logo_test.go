package server

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/admin"
)

// setText: DB trigger jaisa (badle tabhi audit row).
func (f *fakeAdminStore) setText(slot **string, action, id string, val *string, by string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if id != adminIPO {
		return false, admin.ErrNotFound
	}
	old := *slot
	if (old == nil && val == nil) || (old != nil && val != nil && *old == *val) {
		return false, nil
	}
	*slot = val
	f.audit = append([]admin.AuditEntry{{ID: int64(len(f.audit) + 1), At: time.Now(), AdminEmail: by,
		Action: action, IPOID: &id, OldValue: old, NewValue: val}}, f.audit...)
	return true, nil
}

func (f *fakeAdminStore) SetLogo(_ context.Context, id, u, by string) (bool, error) {
	return f.setText(&f.logo, "ipo.logo.update", id, &u, by)
}

func (f *fakeAdminStore) SetWebsite(_ context.Context, id string, site *string, by string) (bool, error) {
	return f.setText(&f.site, "ipo.website.update", id, site, by)
}

type fakeLogos struct {
	keys, types []string
	err         error
}

func (f *fakeLogos) Put(_ context.Context, bucket, key, contentType string, _ []byte) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.keys, f.types = append(f.keys, bucket+"/"+key), append(f.types, contentType)
	return "https://cdn.example.com/storage/v1/object/public/" + bucket + "/" + key, nil
}

func (a testApp) sendRaw(t *testing.T, target, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("PUT", target, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminTok)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, req)
	return rec
}

var (
	pngBytes  = []byte("\x89PNG\r\n\x1a\n-not-a-real-image-")
	jpgBytes  = []byte("\xff\xd8\xff\xe0 fake")
	webpBytes = []byte("RIFF\x10\x00\x00\x00WEBPVP8 fake")
	svgBytes  = []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><path d="M0 0h8v8z"/></svg>`)
)

const logoPath = "/api/v1/admin/ipos/" + adminIPO + "/logo"

func TestAdminLogoUpload(t *testing.T) {
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	logos := &fakeLogos{}
	a.Admin.Logos = logos

	rec := a.sendRaw(t, logoPath, "image/png", pngBytes)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(rec.Body.String(), `"changed":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(logos.keys) != 1 || !strings.HasPrefix(logos.keys[0], "ipo-logos/"+adminIPO+"/") || !strings.HasSuffix(logos.keys[0], ".png") ||
		len(logos.keys[0]) != len("ipo-logos/"+adminIPO+"/")+12+len(".png") {
		t.Fatalf("keys %v", logos.keys)
	}
	want := "https://cdn.example.com/storage/v1/object/public/" + logos.keys[0]
	if st.logo == nil || *st.logo != want || !strings.Contains(rec.Body.String(), `"logo_url":"`+want+`"`) {
		t.Fatalf("logo %v body %s", st.logo, rec.Body)
	}
	// Audit row admin ke email ke saath; list me bhi dikhe.
	if len(st.audit) != 1 || st.audit[0].Action != "ipo.logo.update" || st.audit[0].AdminEmail != "dev@example.com" ||
		st.audit[0].OldValue != nil || *st.audit[0].NewValue != want {
		t.Fatalf("audit %+v", st.audit)
	}
	if rec := a.send(t, "GET", "/api/v1/admin/ipos", ""); !strings.Contains(rec.Body.String(), `"logo_url":"`+want+`"`) ||
		!strings.Contains(rec.Body.String(), `"company_website":null`) {
		t.Fatal(rec.Body.String())
	}
	// Wahi file dobara: wahi naam, kuch nahi badla, audit nahi badha.
	if rec := a.sendRaw(t, logoPath, "image/png", pngBytes); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"changed":false`) ||
		len(st.audit) != 1 || logos.keys[1] != logos.keys[0] {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// Baaki teen kism; Content-Type ke parameter chalte hain.
	for ct, c := range map[string]struct {
		body []byte
		ext  string
	}{"image/jpeg": {jpgBytes, ".jpg"}, "image/webp": {webpBytes, ".webp"}, "image/svg+xml; charset=utf-8": {svgBytes, ".svg"}} {
		rec := a.sendRaw(t, logoPath, ct, c.body)
		if rec.Code != 200 || !strings.HasSuffix(logos.keys[len(logos.keys)-1], c.ext) ||
			strings.Contains(logos.types[len(logos.types)-1], ";") {
			t.Fatalf("%s: %d %s %v", ct, rec.Code, rec.Body, logos.types)
		}
	}
	if strings.Contains(a.logs.String(), "dev@example.com") || !strings.Contains(a.logs.String(), "ipo logo changed") {
		t.Fatal(a.logs.String())
	}
}

func TestAdminLogoRejects(t *testing.T) {
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	logos := &fakeLogos{}
	a.Admin.Logos = logos

	big := append(bytes.Clone(pngBytes), bytes.Repeat([]byte{0}, admin.MaxLogoBytes)...)
	if rec := a.sendRaw(t, logoPath, "image/png", big); rec.Code != 413 || decodeError(t, rec).Error.Code != "payload_too_large" {
		t.Fatalf("big: %d %s", rec.Code, rec.Body)
	}
	// Theek 500 KB chalta hai.
	if rec := a.sendRaw(t, logoPath, "image/png", big[:admin.MaxLogoBytes]); rec.Code != 200 {
		t.Fatalf("exact limit: %d %s", rec.Code, rec.Body)
	}
	before := len(logos.keys)
	for _, ct := range []string{"image/gif", "application/json", "text/html", "application/octet-stream", "", "image/"} {
		if rec := a.sendRaw(t, logoPath, ct, pngBytes); rec.Code != 415 || decodeError(t, rec).Error.Code != "unsupported_media_type" {
			t.Fatalf("%q: %d %s", ct, rec.Code, rec.Body)
		}
	}
	svg := func(inner string) []byte {
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg">` + inner + `</svg>`)
	}
	for name, c := range map[string]struct {
		ct   string
		body []byte
	}{
		"png naam, jpg bytes": {"image/png", jpgBytes},
		"jpg naam, png bytes": {"image/jpeg", pngBytes},
		"webp naam, html":     {"image/webp", []byte("<html><body>hi</body></html>")},
		"svg nahi":            {"image/svg+xml", []byte("<html></html>")},
		"svg script":          {"image/svg+xml", svg(`<SCRIPT>alert(1)</SCRIPT>`)},
		"svg onload":          {"image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onLoad = "x()"></svg>`)},
		"svg js href":         {"image/svg+xml", svg(`<a href="JavaScript:x()">a</a>`)},
		"svg foreignObject":   {"image/svg+xml", svg(`<foreignObject><body/></foreignObject>`)},
		"svg entity":          {"image/svg+xml", []byte(`<!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]><svg>&x;</svg>`)},
		"svg binary":          {"image/svg+xml", []byte("<svg>\xff\xfe</svg>")},
	} {
		rec := a.sendRaw(t, logoPath, c.ct, c.body)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), "invalid_image") {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// Khaali body: Huma khud 400 deta hai.
	if rec := a.sendRaw(t, logoPath, "image/png", nil); rec.Code != 400 || decodeError(t, rec).Error.Code != "bad_request" {
		t.Fatalf("khaali: %d %s", rec.Code, rec.Body)
	}
	if len(logos.keys) != before || len(st.audit) != 1 {
		t.Fatalf("galat file Storage/DB tak pahunchi: %v, audit %d", logos.keys[before:], len(st.audit))
	}
	// Anjaan IPO / galat id: 404, DB me kuch nahi.
	for _, id := range []string{"22222222-2222-4222-8222-222222222222", "nahi-hai"} {
		if rec := a.sendRaw(t, "/api/v1/admin/ipos/"+id+"/logo", "image/png", pngBytes); rec.Code != 404 {
			t.Fatalf("%s: %d", id, rec.Code)
		}
	}
	// Storage down: 503, DB nahi chhua, error ka text bahar nahi.
	logos.err = errors.New("storage: unexpected status 500")
	calls := st.calls
	rec := a.sendRaw(t, logoPath, "image/jpeg", jpgBytes)
	if rec.Code != 503 || decodeError(t, rec).Error.Code != "logo_storage_unavailable" || st.calls != calls ||
		strings.Contains(rec.Body.String(), "status 500") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// STORAGE_* nahi: 503 logo_storage_not_configured.
	a.Admin.Logos = nil
	if rec := a.sendRaw(t, logoPath, "image/png", pngBytes); rec.Code != 503 || decodeError(t, rec).Error.Code != "logo_storage_not_configured" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// Admin nahi: 403, body padhne se pehle.
	other, ost := adminApp(t, "dev@example.com", "boss@gmail.com")
	if rec := other.sendRaw(t, logoPath, "image/png", pngBytes); rec.Code != 403 || ost.calls != 0 {
		t.Fatalf("non-admin: %d", rec.Code)
	}
	if rec := other.send(t, "PUT", "/api/v1/admin/ipos/"+adminIPO+"/website", `{"company_website":"https://example.com"}`); rec.Code != 403 {
		t.Fatalf("non-admin website: %d", rec.Code)
	}
}

func TestAdminWebsite(t *testing.T) {
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	put := func(body string) *httptest.ResponseRecorder {
		return a.send(t, "PUT", "/api/v1/admin/ipos/"+adminIPO+"/website", body)
	}
	rec := put(`{"company_website":" https://WWW.Example.com/about "}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"company_website":"https://www.example.com/about"`) ||
		!strings.Contains(rec.Body.String(), `"changed":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec = put(`{"company_website":"https://www.example.com/about"}`); !strings.Contains(rec.Body.String(), `"changed":false`) {
		t.Fatal(rec.Body)
	}
	if rec = a.send(t, "GET", "/api/v1/admin/ipos", ""); !strings.Contains(rec.Body.String(), `"company_website":"https://www.example.com/about"`) {
		t.Fatal(rec.Body)
	}
	calls := st.calls
	for _, bad := range []string{
		`{"company_website":"http://example.com"}`, `{"company_website":"example.com"}`, `{"company_website":""}`,
		`{"company_website":"https://localhost"}`, `{"company_website":"https://user:pw@example.com"}`,
		`{"company_website":"https://example.com:8443"}`, `{"company_website":"javascript:alert(1)"}`,
		`{"company_website":"https://exa mple.com"}`, `{"company_website":"https://example.com/` + strings.Repeat("a", 200) + `"}`,
		`{"company_website":5}`, `{}`,
	} {
		rec := put(bad)
		if rec.Code != 422 || decodeError(t, rec).Error.Code != "validation_error" || strings.Contains(rec.Body.String(), "user:pw") {
			t.Fatalf("%s: %d %s", bad[:min(len(bad), 60)], rec.Code, rec.Body)
		}
	}
	if st.calls != calls {
		t.Fatal("store called on bad input")
	}
	// null = hatao. Audit: set, phir clear.
	if rec = put(`{"company_website":null}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"changed":true`) || st.site != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(st.audit) != 2 || st.audit[0].Action != "ipo.website.update" || st.audit[0].NewValue != nil ||
		*st.audit[0].OldValue != "https://www.example.com/about" || st.audit[1].AdminEmail != "dev@example.com" {
		t.Fatalf("audit %+v", st.audit)
	}
	if rec = a.send(t, "PUT", "/api/v1/admin/ipos/99999999-9999-4999-8999-999999999999/website", `{"company_website":null}`); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
}
