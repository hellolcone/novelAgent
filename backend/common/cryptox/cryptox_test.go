package cryptox

import "testing"

func TestCipherEncryptDecrypt(t *testing.T) {
	secret := "unit-test-secret-key"
	plain := "sk-live-1234567890abcdef"

	c, err := NewCipher(secret)
	if err != nil {
		t.Fatalf("NewCipher failed: %v", err)
	}

	enc, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if enc == "" || enc == plain {
		t.Fatalf("expected non-empty ciphertext different from plaintext, got %q", enc)
	}

	dec, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("got %q, want %q", dec, plain)
	}

	wrong, err := NewCipher("wrong-secret")
	if err != nil {
		t.Fatalf("NewCipher(wrong) failed: %v", err)
	}
	if _, err := wrong.Decrypt(enc); err == nil {
		t.Fatal("expected error when decrypting with wrong secret")
	}

	if got, err := c.Encrypt(""); err != nil || got != "" {
		t.Fatalf("empty encrypt got (%q, %v), want (\"\", nil)", got, err)
	}
	if got, err := c.Decrypt(""); err != nil || got != "" {
		t.Fatalf("empty decrypt got (%q, %v), want (\"\", nil)", got, err)
	}
	if _, err := NewCipher(""); err == nil {
		t.Fatal("expected error when initializing cipher with empty secret")
	}
}

func TestValidateSecret(t *testing.T) {
	if err := ValidateSecret(""); err == nil {
		t.Fatal("expected empty secret rejected")
	}
	if err := ValidateSecret("too-short"); err == nil {
		t.Fatal("expected short secret rejected")
	}
	if err := ValidateSecret("<CHANGE_TO_A_STRONG_RANDOM_SECRET>"); err == nil {
		t.Fatal("expected placeholder secret rejected")
	}
	if err := ValidateSecret("a-strong-random-secret-0123456789"); err != nil {
		t.Fatalf("expected valid secret accepted, got %v", err)
	}
}

func TestReusableCipher(t *testing.T) {
	c := MustNewCipher("a-strong-random-secret-0123456789")
	enc, err := c.Encrypt("sk-reusable-test")
	if err != nil || enc == "" {
		t.Fatalf("Cipher.Encrypt failed: enc=%q err=%v", enc, err)
	}
	dec, err := c.Decrypt(enc)
	if err != nil || dec != "sk-reusable-test" {
		t.Fatalf("Cipher.Decrypt got (%q, %v), want %q", dec, err, "sk-reusable-test")
	}
}

func TestMaskKey(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"short", "****"},
		{"12345678", "****"},
		{"ark-90b356bc-87ddf", "ark-****7ddf"},
	}
	for _, tc := range tests {
		if got := MaskKey(tc.in); got != tc.want {
			t.Errorf("MaskKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
