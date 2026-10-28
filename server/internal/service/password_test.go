package service

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestPasswordHash(t *testing.T) {
	hash, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("unexpected hash format %q", hash)
	}
	if again, _ := hashPassword("correct horse"); again == hash {
		t.Error("same password produced identical hash; salt not random")
	}
	if !checkPassword(hash, "correct horse") {
		t.Error("correct password rejected")
	}
	if checkPassword(hash, "wrong horse") {
		t.Error("wrong password accepted")
	}
}

func TestPasswordUsesStoredParams(t *testing.T) {
	salt := make([]byte, argonSaltLen)
	key := argon2.IDKey([]byte("correct horse"), salt, 1, 8*1024, 1, argonKeyLen)
	other := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s", b64.EncodeToString(salt), b64.EncodeToString(key))
	if !checkPassword(other, "correct horse") {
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
		if checkPassword(hash, "correct horse") {
			t.Errorf("checkPassword accepted malformed hash %q", hash)
		}
	}
}
