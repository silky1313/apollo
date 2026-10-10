package auth

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/argon2"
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
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("unexpected hash format %q", hash)
	}
	if again, _ := HashPassword("correct horse"); again == hash {
		t.Error("same password produced identical hash; salt not random")
	}
	if !CheckPassword(hash, "correct horse") {
		t.Error("correct password rejected")
	}
	if CheckPassword(hash, "wrong horse") {
		t.Error("wrong password accepted")
	}
}

func TestPasswordUsesStoredParams(t *testing.T) {
	salt := make([]byte, argonSaltLen)
	key := argon2.IDKey([]byte("correct horse"), salt, 1, 8*1024, 1, argonKeyLen)
	other := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s", b64.EncodeToString(salt), b64.EncodeToString(key))
	if !CheckPassword(other, "correct horse") {
		t.Error("hash with non-default params rejected")
	}
}

func TestPasswordRejectsMalformed(t *testing.T) {
	for _, hash := range []string{
		"",
		"plaintext",
		"$2a$10$Y4PDZPX5ajHEI8CiOYLyfudx52j81t6k7YiM4Kl3Mq2j5CIzBKkXe",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=16$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
	} {
		if CheckPassword(hash, "correct horse") {
			t.Errorf("CheckPassword accepted malformed hash %q", hash)
		}
	}
}
