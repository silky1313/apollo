package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestIssueAndParse(t *testing.T) {
	token, err := Generate("secret", time.Hour, 42)
	if err != nil {
		t.Fatal(err)
	}
	id, err := Parse("secret", token)
	if err != nil || id != 42 {
		t.Fatalf("Parse() = %d, %v; want 42, nil", id, err)
	}
}

func TestParseRejects(t *testing.T) {
	other, _ := Generate("other", time.Hour, 42)
	expired, _ := Generate("secret", -time.Minute, 42)
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
		Subject:   "42",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	noExp, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "42"}).
		SignedString([]byte("secret"))

	for name, token := range map[string]string{
		"wrong secret": other,
		"expired":      expired,
		"alg none":     none,
		"no exp":       noExp,
		"garbage":      "not-a-jwt",
	} {
		if _, err := Parse("secret", token); err == nil {
			t.Errorf("%s: Parse() accepted token", name)
		}
	}
}

func TestPasswordHash(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "correct horse") {
		t.Error("correct password rejected")
	}
	if CheckPassword(hash, "wrong horse") {
		t.Error("wrong password accepted")
	}
}
