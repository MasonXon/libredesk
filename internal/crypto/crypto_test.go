package crypto

import (
	"errors"
	"strings"
	"testing"
)

const testKey = "0123456789abcdef0123456789abcdef"

func TestEncryptDecryptRoundTrip(t *testing.T) {
	encrypted, err := Encrypt("secret value", testKey)
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(encrypted) || strings.Contains(encrypted, "secret value") {
		t.Fatalf("encrypted value = %q", encrypted)
	}
	decrypted, err := Decrypt(encrypted, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != "secret value" {
		t.Fatalf("decrypted value = %q", decrypted)
	}
}

func TestEncryptKeepsCiphertextForCurrentKey(t *testing.T) {
	encrypted, err := Encrypt("secret value", testKey)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Encrypt(encrypted, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if again != encrypted {
		t.Fatalf("Encrypt re-encrypted ciphertext for the same key")
	}
	decrypted, err := Decrypt(again, testKey)
	if err != nil || decrypted != "secret value" {
		t.Fatalf("decrypted value = %q, err = %v", decrypted, err)
	}
}

func TestEncryptTreatsOtherKeyCiphertextAsPlaintext(t *testing.T) {
	oldCiphertext, err := Encrypt("secret value", testKey)
	if err != nil {
		t.Fatal(err)
	}
	otherKey := "abcdef0123456789abcdef0123456789"
	reencrypted, err := Encrypt(oldCiphertext, otherKey)
	if err != nil {
		t.Fatal(err)
	}
	if reencrypted == oldCiphertext || !IsEncrypted(reencrypted) {
		t.Fatalf("re-encrypted value = %q", reencrypted)
	}
	decrypted, err := Decrypt(reencrypted, otherKey)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != oldCiphertext {
		t.Fatalf("decrypted value = %q, want previous ciphertext", decrypted)
	}
	if _, err := Decrypt(reencrypted, testKey); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("decrypting with old key = %v, want ErrDecryptionFailed", err)
	}
}

func TestEncryptEncryptsPrefixedPlaintext(t *testing.T) {
	plaintext := "enc:this is not ciphertext"
	encrypted, err := Encrypt(plaintext, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == plaintext {
		t.Fatal("prefixed plaintext was returned unchanged")
	}
	decrypted, err := Decrypt(encrypted, testKey)
	if err != nil || decrypted != plaintext {
		t.Fatalf("decrypted value = %q, err = %v", decrypted, err)
	}
}

func TestDecryptPlaintextPassesThrough(t *testing.T) {
	decrypted, err := Decrypt("plain value", testKey)
	if err != nil || decrypted != "plain value" {
		t.Fatalf("decrypted value = %q, err = %v", decrypted, err)
	}
}

func TestEncryptRejectsInvalidKey(t *testing.T) {
	if _, err := Encrypt("secret value", "short"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Encrypt error = %v, want ErrInvalidKey", err)
	}
	if _, err := Encrypt("enc:value", "short"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Encrypt prefixed value error = %v, want ErrInvalidKey", err)
	}
}
