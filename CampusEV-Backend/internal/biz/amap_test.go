package biz

import (
	"strings"
	"testing"
)

func TestEncryptAMapConfigRoundTrip(t *testing.T) {
	secrets := AMapSecrets{JSKey: "demo-js-key", SecurityJsCode: "demo-security-code"}
	payload, err := EncryptAMapConfig("token-a", secrets)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Alg != "AES-256-GCM" || payload.Nonce == "" || payload.Ciphertext == "" {
		t.Fatalf("incomplete payload: %+v", payload)
	}
	if strings.Contains(payload.Ciphertext, secrets.JSKey) || strings.Contains(payload.Ciphertext, secrets.SecurityJsCode) {
		t.Fatal("ciphertext leaked plaintext key")
	}
	got, err := DecryptAMapConfig("token-a", payload)
	if err != nil {
		t.Fatal(err)
	}
	if got != secrets {
		t.Fatalf("got %+v", got)
	}
	if _, err := DecryptAMapConfig("token-b", payload); err == nil {
		t.Fatal("other token should not decrypt")
	}
}
