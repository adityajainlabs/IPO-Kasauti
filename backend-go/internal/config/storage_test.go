package config

import (
	"fmt"
	"strings"
	"testing"
)

func storageEnv() map[string]string {
	return map[string]string{
		"STORAGE_S3_ENDPOINT":          "https://abcdefgh.storage.supabase.co/storage/v1/s3/",
		"STORAGE_S3_REGION":            "ap-south-1",
		"STORAGE_S3_ACCESS_KEY_ID":     "0123456789abcdef0123456789abcdef",
		"STORAGE_S3_SECRET_ACCESS_KEY": "not-a-real-secret-0123456789abcdef",
		"STORAGE_PUBLIC_BASE_URL":      "https://abcdefgh.supabase.co/storage/v1/object/public",
	}
}

func lookup(env map[string]string) Lookup {
	return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
}

func TestStorageSettings(t *testing.T) {
	// Kuch nahi: band, koi error nahi.
	s, err := FromLookup(lookup(map[string]string{}))
	if err != nil || s.Storage.Enabled() {
		t.Fatal(err, s.Storage.Enabled())
	}
	s, err = FromLookup(lookup(storageEnv()))
	if err != nil {
		t.Fatal(err)
	}
	st := s.Storage
	if !st.Enabled() || st.Endpoint != "https://abcdefgh.storage.supabase.co/storage/v1/s3" || st.Region != "ap-south-1" ||
		st.PublicBase != "https://abcdefgh.supabase.co/storage/v1/object/public" ||
		st.SecretKey.Reveal() != "not-a-real-secret-0123456789abcdef" {
		t.Fatalf("%+v", st)
	}
	if out := fmt.Sprintf("%v %+v %#v", st, st, st.SecretKey); strings.Contains(out, "not-a-real-secret") {
		t.Fatal("secret chhap gaya")
	}
	for _, n := range StorageNames {
		found := false
		for _, m := range Names {
			found = found || m == n
		}
		if !found {
			t.Fatalf("%s config.Names me nahi", n)
		}
	}
}

func TestStorageSettingsErrors(t *testing.T) {
	// Paanch me se ek bhi gayab: start nahi.
	for _, n := range StorageNames {
		env := storageEnv()
		delete(env, n)
		if _, err := FromLookup(lookup(env)); err == nil || !strings.Contains(err.Error(), "must be set together") {
			t.Fatalf("%s gayab: %v", n, err)
		}
	}
	for name, bad := range map[string]string{
		"STORAGE_S3_ENDPOINT":          "http://abcdefgh.storage.supabase.co/storage/v1/s3",
		"STORAGE_PUBLIC_BASE_URL":      "https://<ref>.supabase.co/storage/v1/object/public",
		"STORAGE_S3_REGION":            "AP SOUTH",
		"STORAGE_S3_ACCESS_KEY_ID":     "bad key!",
		"STORAGE_S3_SECRET_ACCESS_KEY": "<secret access key>",
	} {
		env := storageEnv()
		env[name] = bad
		_, err := FromLookup(lookup(env))
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), bad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	env := storageEnv()
	env["STORAGE_S3_ENDPOINT"] = "https://user:pw@abcdefgh.storage.supabase.co/s3?x=1"
	if _, err := FromLookup(lookup(env)); err == nil || strings.Contains(err.Error(), "pw") {
		t.Fatal(err)
	}
}
