package auth

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}

	hash, err := HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	ok, err := VerifyPassword("correct-horse-battery", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verification to succeed, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail, ok=%v err=%v", ok, err)
	}
}

func TestTokensAndCSRF(t *testing.T) {
	raw, hash, err := NewToken()
	if err != nil || raw == "" || hash == "" {
		t.Fatalf("NewToken failed: raw=%q hash=%q err=%v", raw, hash, err)
	}
	if HashToken(raw) != hash {
		t.Fatal("HashToken mismatch")
	}

	tok, err := NewCSRFToken()
	if err != nil || tok == "" {
		t.Fatalf("NewCSRFToken failed: %v", err)
	}
	if !VerifyCSRF(tok, tok) {
		t.Fatal("expected matching CSRF tokens to verify")
	}
	if VerifyCSRF(tok, "different") || VerifyCSRF("", "") {
		t.Fatal("expected mismatched or empty CSRF tokens to fail")
	}
}
