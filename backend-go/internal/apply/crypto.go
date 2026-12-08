package apply

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

// KeyVersion: investor_enc ka format/key version (applications.enc_key_version).
const KeyVersion = 1

// Keys: APP_ENCRYPTION_KEY se HKDF se do alag keys: AES-256-GCM (investor_enc) aur HMAC-SHA256
// (pan_hmac, request_hash). App-level: key kabhi SQL ya Postgres logs me nahi jaati.
type Keys struct {
	aead cipher.AEAD
	mac  []byte
}

func (Keys) String() string { return "****" }

// NewKeys: base64 ki 32 byte key.
func NewKeys(b64 string) (*Keys, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("APP_ENCRYPTION_KEY must be base64 of 32 bytes")
	}
	encKey, err := hkdf.Key(sha256.New, raw, nil, "ipo-kasauti applications investor_enc v1", 32)
	if err != nil {
		return nil, err
	}
	macKey, err := hkdf.Key(sha256.New, raw, nil, "ipo-kasauti applications hmac v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Keys{aead: aead, mac: macKey}, nil
}

// Seal: nonce(12) || ciphertext+tag. AAD = application id: ek row ka blob doosri row me nahi chalta.
func (k *Keys) Seal(appID string, plain []byte) ([]byte, error) {
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.aead.Seal(nonce, nonce, plain, []byte(appID)), nil
}

// Open: Seal ka ulta. Galti me koi detail nahi.
func (k *Keys) Open(appID string, data []byte) ([]byte, error) {
	n := k.aead.NonceSize()
	if len(data) < n+k.aead.Overhead() {
		return nil, errors.New("investor_enc too short")
	}
	plain, err := k.aead.Open(nil, data[:n], data[n:], []byte(appID))
	if err != nil {
		return nil, errors.New("investor_enc could not be decrypted")
	}
	return plain, nil
}

func (k *Keys) sum(kind string, data []byte) []byte {
	m := hmac.New(sha256.New, k.mac)
	fmt.Fprintf(m, "%s:", kind)
	m.Write(data)
	return m.Sum(nil)
}

// PANHash: ek PAN = ek active application (pan_hmac). Saaf sha256 nahi: PAN ka space chhota hai.
func (k *Keys) PANHash(pan string) []byte { return k.sum("pan", []byte(pan)) }

// RequestHash: Idempotency-Key ke saath body ki pehchaan (PAN andar hai, isliye HMAC).
func (k *Keys) RequestHash(canonical []byte) []byte { return k.sum("request", canonical) }

// newUUID: v4.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
