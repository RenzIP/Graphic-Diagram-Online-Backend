package config

import (
	"os"
	"path/filepath"
	"testing"
)

// These tests only assert presence/absence and non-secret marker values.
// No real credentials, connection strings or tokens are ever read or logged.

func TestLoadDotEnv_ExplicitOverride(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	body := "GRADIOL_TEST_ENV_MARKER=loaded-from-override\nBACKEND_URL=http://localhost:9999\n"
	if err := os.WriteFile(envPath, []byte(body), 0o600); err != nil {
		t.Fatalf("write temp env: %v", err)
	}
	t.Setenv("GRADIOL_ENV_FILE", envPath)

	// godotenv.Load never overrides an existing key, even when its value is
	// empty, so remove the keys we expect the file to populate.
	for _, key := range []string{"GRADIOL_TEST_ENV_MARKER", "BACKEND_URL"} {
		key := key
		original, existed := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(key, original)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}

	loadDotEnv()

	if got := os.Getenv("GRADIOL_TEST_ENV_MARKER"); got != "loaded-from-override" {
		t.Errorf("marker = %q, want loaded-from-override", got)
	}
	if got := os.Getenv("BACKEND_URL"); got != "http://localhost:9999" {
		t.Errorf("BACKEND_URL = %q, want http://localhost:9999", got)
	}
}

func TestLoadDotEnv_MissingOverrideFallsBack(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.env")
	t.Setenv("GRADIOL_ENV_FILE", missing)

	key := "GRADIOL_TEST_FALLBACK_MARKER"
	original, existed := os.LookupEnv(key)
	_ = os.Unsetenv(key)
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, original)
		} else {
			_ = os.Unsetenv(key)
		}
	})

	loadDotEnv()
	if _, ok := os.LookupEnv(key); ok {
		t.Error("unexpected marker populated by fallback .env search")
	}
}

func TestLoad_OAuthRedirectOverrides(t *testing.T) {
	t.Setenv("JWT_SECRET", "unit-test-secret-not-default")
	t.Setenv("GOOGLE_REDIRECT_URI", "http://localhost:8081/api/auth/google/callback")
	t.Setenv("GITHUB_REDIRECT_URI", "http://localhost:8081/api/auth/github/callback")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GoogleRedirectURI != "http://localhost:8081/api/auth/google/callback" {
		t.Errorf("GoogleRedirectURI = %q", cfg.GoogleRedirectURI)
	}
	if cfg.GitHubRedirectURI != "http://localhost:8081/api/auth/github/callback" {
		t.Errorf("GitHubRedirectURI = %q", cfg.GitHubRedirectURI)
	}
}

func TestLoad_OAuthRedirectDefaultsEmpty(t *testing.T) {
	t.Setenv("JWT_SECRET", "unit-test-secret-not-default")
	for _, key := range []string{"GOOGLE_REDIRECT_URI", "GITHUB_REDIRECT_URI"} {
		key := key
		original, existed := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(key, original)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GoogleRedirectURI != "" {
		t.Errorf("GoogleRedirectURI = %q, want empty fallback", cfg.GoogleRedirectURI)
	}
	if cfg.GitHubRedirectURI != "" {
		t.Errorf("GitHubRedirectURI = %q, want empty fallback", cfg.GitHubRedirectURI)
	}
}
