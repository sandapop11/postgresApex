package auth_test

import (
	"strings"
	"testing"

	"apx/internal/auth"
)

func TestPasswordRoundTrip(t *testing.T) {
	h1, err := auth.HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected encoding %q", h1)
	}
	ok, err := auth.VerifyPassword(h1, "s3cret")
	if err != nil || !ok {
		t.Fatalf("verify correct: %v %v", ok, err)
	}
	if ok, _ := auth.VerifyPassword(h1, "wrong"); ok {
		t.Fatal("wrong password verified")
	}
	h2, _ := auth.HashPassword("s3cret")
	if h1 == h2 {
		t.Fatal("hashes of same password must differ (salt)")
	}
	if _, err := auth.VerifyPassword("garbage", "x"); err == nil {
		t.Fatal("want error for malformed hash")
	}
}
