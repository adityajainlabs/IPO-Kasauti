package apply

import (
	"bytes"
	"encoding/base64"
	"testing"
)

var testKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

func TestKeysSealOpen(t *testing.T) {
	k, err := NewKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := k.Seal("app-1", []byte(`{"pan":"ABCPE1234F"}`))
	if err != nil || bytes.Contains(blob, []byte("ABCPE")) || len(blob) < 29 {
		t.Fatal("seal")
	}
	if p, err := k.Open("app-1", blob); err != nil || string(p) != `{"pan":"ABCPE1234F"}` {
		t.Fatal("open")
	}
	if _, err := k.Open("app-2", blob); err == nil {
		t.Fatal("blob opened under another application id")
	}
	if !bytes.Equal(k.PANHash("ABCPE1234F"), k.PANHash("ABCPE1234F")) || bytes.Equal(k.PANHash("ABCPE1234F"), k.RequestHash([]byte("ABCPE1234F"))) {
		t.Fatal("hash")
	}
	other, _ := NewKeys(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32)))
	if bytes.Equal(k.PANHash("ABCPE1234F"), other.PANHash("ABCPE1234F")) {
		t.Fatal("hash not keyed")
	}
	if _, err := NewKeys("c2hvcnQ="); err == nil {
		t.Fatal("short key accepted")
	}
	if id, _ := newUUID(); len(id) != 36 || id[14] != '4' {
		t.Fatal(id)
	}
}
