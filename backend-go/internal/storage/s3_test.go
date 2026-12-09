package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

// AWS ke docs ka udaharan ("Signature Calculations for the Authorization Header", GET Object).
// Keys AWS ki chhapi hui nakli keys hain.
const (
	docKey    = "AKIAIOSFODNN7EXAMPLE"
	docSecret = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	emptySum  = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

func TestAuthorizationMatchesAWSExample(t *testing.T) {
	got := authorization("GET", "/test.txt", map[string]string{
		"host":                 "examplebucket.s3.amazonaws.com",
		"range":                "bytes=0-9",
		"x-amz-content-sha256": emptySum,
		"x-amz-date":           "20130524T000000Z",
	}, docKey, docSecret, "us-east-1")
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request," +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date," +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func settings(endpoint string) config.StorageSettings {
	s, err := config.FromLookup(func(k string) (string, bool) {
		v, ok := map[string]string{
			"STORAGE_S3_ENDPOINT": endpoint, "STORAGE_S3_REGION": "ap-south-1",
			"STORAGE_S3_ACCESS_KEY_ID": docKey, "STORAGE_S3_SECRET_ACCESS_KEY": docSecret,
			"STORAGE_PUBLIC_BASE_URL": "https://cdn.example.com/storage/v1/object/public/",
		}[k]
		return v, ok
	})
	if err != nil {
		panic(err)
	}
	return s.Storage
}

func TestPutSignsAndReturnsPublicURL(t *testing.T) {
	body := []byte("\x89PNG\r\n\x1a\nfake")
	var seen *http.Request
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Clone(context.Background())
		got, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c, err := New(settings(srv.URL+"/storage/v1/s3"), nil)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }
	u, err := c.Put(context.Background(), "ipo-logos", "11111111-1111-4111-8111-111111111111/abc123.png", "image/png", body)
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://cdn.example.com/storage/v1/object/public/ipo-logos/11111111-1111-4111-8111-111111111111/abc123.png" {
		t.Fatal(u)
	}
	if seen.Method != "PUT" || seen.URL.Path != "/storage/v1/s3/ipo-logos/11111111-1111-4111-8111-111111111111/abc123.png" ||
		string(got) != string(body) {
		t.Fatalf("%s %s", seen.Method, seen.URL.Path)
	}
	sum := sha256.Sum256(body)
	if seen.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(sum[:]) || seen.Header.Get("Content-Type") != "image/png" ||
		seen.Header.Get("Cache-Control") != CacheForever || seen.Header.Get("X-Amz-Date") != "20261209T100000Z" {
		t.Fatalf("%v", seen.Header)
	}
	// Server jo headers dekhta hai unhi se signature dobara nikalo: wahi aana chahiye.
	want := authorization("PUT", seen.URL.Path, map[string]string{
		"cache-control": seen.Header.Get("Cache-Control"), "content-type": seen.Header.Get("Content-Type"),
		"host": seen.Host, "x-amz-content-sha256": seen.Header.Get("X-Amz-Content-Sha256"),
		"x-amz-date": seen.Header.Get("X-Amz-Date"),
	}, docKey, docSecret, "ap-south-1")
	if seen.Header.Get("Authorization") != want {
		t.Fatalf("got  %s\nwant %s", seen.Header.Get("Authorization"), want)
	}
	if !strings.Contains(want, "/20261209/ap-south-1/s3/aws4_request,SignedHeaders=cache-control;content-type;host;x-amz-content-sha256;x-amz-date,") {
		t.Fatal(want)
	}
}

func TestPutErrorsHideURLAndSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://elsewhere.example.com/")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	c, err := New(settings(srv.URL+"/storage/v1/s3"), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Redirect follow nahi hota: 307 hi error hai.
	_, err = c.Put(context.Background(), "ipo-logos", "a/b.png", "image/png", []byte("x"))
	if err == nil || err.Error() != "storage: unexpected status 307" {
		t.Fatalf("%v", err)
	}
	srv.Close()
	_, err = c.Put(context.Background(), "ipo-logos", "a/b.png", "image/png", []byte("x"))
	if err == nil || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), docSecret) ||
		strings.Contains(err.Error(), "ipo-logos") {
		t.Fatalf("%v", err)
	}
	for _, key := range []string{"", "/a.png", "a/../b.png", "a b.png", "a//b.png", "a?x=1"} {
		if _, err := c.Put(context.Background(), "ipo-logos", key, "image/png", nil); err == nil {
			t.Fatalf("%q maana gaya", key)
		}
	}
	if _, err := New(config.StorageSettings{}, nil); err == nil {
		t.Fatal("khaali settings par client bana")
	}
}
