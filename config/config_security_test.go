package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_RejectsMissingOrDefaultJWTSecretInAllEnvs(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("LOG_LEVEL=debug\n"), 0o600); err != nil {
		t.Fatalf("write temp env: %v", err)
	}

	for _, envName := range []string{"development", "staging", "production"} {
		for _, secret := range []string{"", "dev-secret-change-me"} {
			t.Run(envName+"/"+secret, func(t *testing.T) {
				t.Setenv("GRADIOL_ENV_FILE", envFile)
				t.Setenv("ENV", envName)
				t.Setenv("JWT_SECRET", secret)
				if _, err := Load(); err == nil {
					t.Fatalf("Load must reject JWT_SECRET=%q in ENV=%s", secret, envName)
				}
			})
		}
	}
}

func TestLoad_AcceptsNonDefaultJWTSecret(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("LOG_LEVEL=debug\n"), 0o600); err != nil {
		t.Fatalf("write temp env: %v", err)
	}
	t.Setenv("GRADIOL_ENV_FILE", envFile)
	t.Setenv("ENV", "development")
	t.Setenv("JWT_SECRET", "unit-test-secret-not-default")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load with non-default secret failed: %v", err)
	}
	if cfg.JWTSecret == "dev-secret-change-me" {
		t.Fatal("secret unexpectedly replaced by default")
	}
}
