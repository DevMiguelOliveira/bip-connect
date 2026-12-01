package hostidentity

import (
	"bytes"
	"testing"
)

func TestDPAPIProtectRoundTrip(t *testing.T) {
	plaintext := []byte(`{"hostId":"host-test","token":"test-secret"}`)
	ciphertext, err := protect(plaintext)
	if err != nil {
		t.Fatalf("protect() error = %v", err)
	}
	if bytes.Equal(ciphertext, plaintext) {
		t.Fatal("protected data must not equal plaintext")
	}

	decoded, err := unprotect(ciphertext)
	if err != nil {
		t.Fatalf("unprotect() error = %v", err)
	}
	if !bytes.Equal(decoded, plaintext) {
		t.Fatalf("unprotect() = %q, want %q", decoded, plaintext)
	}
}