package smshook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MSG91DefaultBaseURL: MSG91 control API.
const MSG91DefaultBaseURL = "https://control.msg91.com"

// msg91Timeout: Supabase hook ka poora budget 5s hai; MSG91 ko isse kam.
const msg91Timeout = 4 * time.Second

// Sender sends one OTP SMS. mobile = "91XXXXXXXXXX" (country code, bina "+").
type Sender interface {
	SendOTP(ctx context.Context, mobile, otp string) error
}

// MSG91 sends through the Send OTP v5 API (docs.msg91.com/otp/sendotp):
//
//	POST {base}/api/v5/otp?template_id=..&mobile=91XXXXXXXXXX&otp=......   header authkey
//
// OTP Supabase banata hai; MSG91 ko "otp" param me apni value dete hain (template me ##OTP##).
// MSG91 galti HTTP 200 ke saath bhi bhejta hai, isliye body ka "type" dekhte hain.
type MSG91 struct {
	BaseURL    string // "" = MSG91DefaultBaseURL (tests: httptest)
	AuthKey    string
	TemplateID string
	HTTP       *http.Client
}

// ErrSend: MSG91 ne SMS nahi liya. Message me kabhi URL (usme OTP aur phone hain), auth key,
// ya MSG91 ka text nahi.
type ErrSend struct{ Reason string }

func (e *ErrSend) Error() string { return "msg91: " + e.Reason }

func (m *MSG91) SendOTP(ctx context.Context, mobile, otp string) error {
	base := strings.TrimRight(m.BaseURL, "/")
	if base == "" {
		base = MSG91DefaultBaseURL
	}
	q := url.Values{"template_id": {m.TemplateID}, "mobile": {mobile}, "otp": {otp}}
	ctx, cancel := context.WithTimeout(ctx, msg91Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v5/otp?"+q.Encode(), bytes.NewReader([]byte("{}")))
	if err != nil {
		return &ErrSend{Reason: "request could not be built"}
	}
	req.Header.Set("authkey", m.AuthKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	hc := m.HTTP
	if hc == nil {
		hc = &http.Client{}
	}
	noRedirect := *hc
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := noRedirect.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil {
			err = ue.Err // url.Error ke message me poora URL (OTP samet) hota hai
		}
		if ctx.Err() != nil {
			return &ErrSend{Reason: "timeout"}
		}
		return &ErrSend{Reason: fmt.Sprintf("network error (%T)", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var r struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(body, &r)
	if resp.StatusCode != http.StatusOK || r.Type != "success" {
		t := r.Type
		if t != "error" && t != "success" {
			t = "unknown"
		}
		return &ErrSend{Reason: fmt.Sprintf("HTTP %d type=%s", resp.StatusCode, t)}
	}
	return nil
}
