package config

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// StorageNames: Supabase Storage (S3 protocol) ke variables. Paanchon saath, ya koi nahi.
var StorageNames = []string{"STORAGE_S3_ENDPOINT", "STORAGE_S3_REGION", "STORAGE_S3_ACCESS_KEY_ID",
	"STORAGE_S3_SECRET_ACCESS_KEY", "STORAGE_PUBLIC_BASE_URL"}

// StorageSettings: admin ke logo upload ke liye. Yeh Storage ki S3 access key hai (sirf Storage tak
// pahunch), Supabase ki service-role/secret key nahi.
type StorageSettings struct {
	Endpoint    string // https://<ref>.storage.supabase.co/storage/v1/s3
	Region      string
	AccessKeyID string
	SecretKey   *Secret
	PublicBase  string // https://<ref>.supabase.co/storage/v1/object/public
}

// Enabled: paanchon values set hain.
func (s *StorageSettings) Enabled() bool { return s.SecretKey != nil }

var (
	storageRegionRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	storageKeyIDRe  = regexp.MustCompile(`^[A-Za-z0-9]{8,128}$`)
)

func (s *Settings) loadStorage(get func(string) string) error {
	vals := make([]string, len(StorageNames))
	set := 0
	for i, n := range StorageNames {
		if vals[i] = get(n); vals[i] != "" {
			set++
		}
	}
	if set == 0 {
		return nil
	}
	if set != len(StorageNames) {
		return errors.New("STORAGE_S3_ENDPOINT, STORAGE_S3_REGION, STORAGE_S3_ACCESS_KEY_ID, " +
			"STORAGE_S3_SECRET_ACCESS_KEY and STORAGE_PUBLIC_BASE_URL must be set together")
	}
	endpoint, err := s.storageURL("STORAGE_S3_ENDPOINT", vals[0])
	if err != nil {
		return err
	}
	public, err := s.storageURL("STORAGE_PUBLIC_BASE_URL", vals[4])
	if err != nil {
		return err
	}
	if !storageRegionRe.MatchString(vals[1]) {
		return errors.New("STORAGE_S3_REGION must look like ap-south-1")
	}
	if !storageKeyIDRe.MatchString(vals[2]) {
		return errors.New("STORAGE_S3_ACCESS_KEY_ID must be the S3 access key id (letters and digits)")
	}
	if len(vals[3]) < 16 || strings.ContainsAny(vals[3], " <>") {
		return errors.New("STORAGE_S3_SECRET_ACCESS_KEY must be the S3 secret access key")
	}
	s.Storage = StorageSettings{Endpoint: endpoint, Region: vals[1], AccessKeyID: vals[2],
		SecretKey: &Secret{vals[3]}, PublicBase: public}
	return nil
}

// storageURL: https URL, bina query/user ke; aakhir ka / hata kar. http sirf local/test me localhost par.
func (s *Settings) storageURL(name, raw string) (string, error) {
	bad := errors.New(name + " must be an https URL without query or credentials")
	if strings.ContainsAny(raw, "<> ") {
		return "", errors.New(name + " still holds a placeholder (<ref>)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", bad
	}
	local := !s.IsDeployed() && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", bad
	}
	return strings.TrimRight(u.String(), "/"), nil
}
