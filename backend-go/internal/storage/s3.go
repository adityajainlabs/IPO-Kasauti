// Package storage uploads objects to Supabase Storage over its S3 protocol (AWS Signature V4).
// Sirf PUT object; koi SDK nahi. Error me URL, key ya secret kabhi nahi.
package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

const (
	putTimeout = 20 * time.Second
	// CacheForever: object ka naam content hash se banta hai, isliye URL ka content kabhi nahi badalta.
	CacheForever = "public, max-age=31536000, immutable"
)

// Client: ek Storage project. Zero value kaam ka nahi; New se banao.
type Client struct {
	endpoint   *url.URL // .../storage/v1/s3
	region     string
	accessKey  string
	secret     *config.Secret
	publicBase string
	http       *http.Client
	now        func() time.Time
}

// New: hc nil = apna client. Redirect kabhi follow nahi (signature doosre host par na jaaye).
func New(s config.StorageSettings, hc *http.Client) (*Client, error) {
	if !s.Enabled() {
		return nil, errors.New("storage: not configured")
	}
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("storage: bad endpoint")
	}
	c := http.Client{Timeout: putTimeout}
	if hc != nil {
		c = *hc
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{endpoint: u, region: s.Region, accessKey: s.AccessKeyID, secret: s.SecretKey,
		publicBase: s.PublicBase, http: &c, now: time.Now}, nil
}

// Put: body ko bucket/key par rakhta hai (pehle se ho to badal deta hai) aur public URL lautata hai.
// key me sirf [A-Za-z0-9._/-] chalte hain.
func (c *Client) Put(ctx context.Context, bucket, key, contentType string, body []byte) (string, error) {
	if !safePath(bucket) || !safePath(key) || strings.Contains(bucket, "/") {
		return "", errors.New("storage: bad object name")
	}
	ctx, cancel := context.WithTimeout(ctx, putTimeout)
	defer cancel()

	path := strings.TrimRight(c.endpoint.Path, "/") + "/" + bucket + "/" + key
	target := *c.endpoint
	target.Path, target.RawPath = path, ""
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target.String(), bytes.NewReader(body))
	if err != nil {
		return "", errors.New("storage: bad request")
	}
	sum := sha256.Sum256(body)
	headers := map[string]string{
		"cache-control":        CacheForever,
		"content-type":         contentType,
		"host":                 c.endpoint.Host,
		"x-amz-content-sha256": hex.EncodeToString(sum[:]),
		"x-amz-date":           c.now().UTC().Format(amzTime),
	}
	auth := authorization(http.MethodPut, path, headers, c.accessKey, c.secret.Reveal(), c.region)
	for k, v := range headers {
		if k != "host" {
			req.Header.Set(k, v)
		}
	}
	req.Header.Set("Authorization", auth)
	req.ContentLength = int64(len(body))

	resp, err := c.http.Do(req)
	if err != nil {
		// url.Error me poora URL hota hai: sirf kism batao.
		return "", fmt.Errorf("storage: request failed (%T)", errors.Unwrap(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("storage: unexpected status %d", resp.StatusCode)
	}
	return c.publicBase + "/" + bucket + "/" + key, nil
}

func safePath(s string) bool {
	if s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, "..") || strings.Contains(s, "//") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/-", r)) {
			return false
		}
	}
	return true
}

const amzTime = "20060102T150405Z"

// authorization: AWS Signature V4 (service s3) ka Authorization header. headers ke naam lowercase,
// host / x-amz-date / x-amz-content-sha256 samet; saare sign hote hain. canonicalURI pehle se
// URI-encoded (S3 me ek hi baar encode hota hai).
func authorization(method, canonicalURI string, headers map[string]string, accessKey, secret, region string) string {
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canon strings.Builder
	for _, k := range names {
		canon.WriteString(k + ":" + strings.Join(strings.Fields(headers[k]), " ") + "\n")
	}
	signed := strings.Join(names, ";")
	request := strings.Join([]string{method, canonicalURI, "", canon.String(), signed, headers["x-amz-content-sha256"]}, "\n")

	amzDate := headers["x-amz-date"]
	day := amzDate[:8]
	scope := day + "/" + region + "/s3/aws4_request"
	reqSum := sha256.Sum256([]byte(request))
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(reqSum[:])

	k := mac([]byte("AWS4"+secret), day)
	k = mac(k, region)
	k = mac(k, "s3")
	k = mac(k, "aws4_request")
	return "AWS4-HMAC-SHA256 Credential=" + accessKey + "/" + scope + ",SignedHeaders=" + signed +
		",Signature=" + hex.EncodeToString(mac(k, toSign))
}

func mac(key []byte, msg string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(msg))
	return h.Sum(nil)
}
