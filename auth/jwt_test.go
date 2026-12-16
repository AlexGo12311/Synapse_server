package auth

import (
	"strings"
	"testing"
)

func TestInitSecretRequiresAtLeast32Bytes(t *testing.T) {
	t.Setenv("SECRET_KEY", "too-short")
	if err := InitSecret(); err == nil {
		t.Fatal("InitSecret should reject a short secret")
	}

	secretValue := strings.Repeat("a", 32)
	t.Setenv("SECRET_KEY", secretValue)
	if err := InitSecret(); err != nil {
		t.Fatalf("InitSecret rejected a 32-byte secret: %v", err)
	}
	if got := string(GetSecret()); got != secretValue {
		t.Fatalf("GetSecret() = %q, want configured value", got)
	}
}
