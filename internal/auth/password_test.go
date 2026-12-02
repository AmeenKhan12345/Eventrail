package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashVerify(t *testing.T) {
	const password = "correct-horse-battery"

	first, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword again: %v", err)
	}
	if first == second {
		t.Fatal("expected different salts / encodings for the same password")
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("PHC prefix = %q", first)
	}

	ok, err := VerifyPassword(password, first)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword same password: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong-password", first)
	if err != nil || ok {
		t.Fatalf("VerifyPassword wrong password: ok=%v err=%v", ok, err)
	}
	_, err = VerifyPassword(password, "not-a-phc")
	if err == nil {
		t.Fatal("expected parse error")
	}
}
