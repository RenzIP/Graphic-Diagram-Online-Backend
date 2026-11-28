package handler

import (
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/RenzIP/Graphic-Diagram-Online/config"
)

// Tests use placeholder ids only. No real client id/secret is read or logged.

func TestOAuthRedirectURI_FallbackAndOverride(t *testing.T) {
	legacy := &AuthHandler{cfg: &config.Config{BackendURL: "http://localhost:8080"}}
	cases := []struct {
		provider string
		want     string
	}{
		{"google", "http://localhost:8080/api/auth/google/callback"},
		{"github", "http://localhost:8080/api/auth/github/callback"},
	}
	for _, tc := range cases {
		if got := legacy.oauthRedirectURI(tc.provider); got != tc.want {
			t.Errorf("fallback %s = %q, want %q", tc.provider, got, tc.want)
		}
	}

	over := &AuthHandler{cfg: &config.Config{
		BackendURL:        "http://localhost:8080",
		GoogleRedirectURI: "http://localhost:8081/api/auth/google/callback",
		GitHubRedirectURI: "http://localhost:8081/api/auth/github/callback",
	}}
	if got := over.oauthRedirectURI("google"); got != over.cfg.GoogleRedirectURI {
		t.Errorf("google override = %q", got)
	}
	if got := over.oauthRedirectURI("github"); got != over.cfg.GitHubRedirectURI {
		t.Errorf("github override = %q", got)
	}
}

func TestOAuthLoginRedirect_BuildsProviderURL(t *testing.T) {
	cfg := &config.Config{
		Env:                "development",
		BackendURL:         "http://localhost:8080",
		FrontendURL:        "http://localhost:3001",
		GoogleClientID:     "test-google-client-id",
		GoogleRedirectURI:  "http://localhost:8081/api/auth/google/callback",
		GitHubClientID:     "test-github-client-id",
		GitHubRedirectURI:  "http://localhost:8081/api/auth/github/callback",
	}
	h := &AuthHandler{cfg: cfg}
	app := fiber.New()
	app.Get("/api/auth/google", h.GoogleLogin)
	app.Get("/api/auth/github", h.GitHubLogin)

	cases := []struct {
		path        string
		host        string
		wantID      string
		wantPort    string
		wantCookie  bool
	}{
		{"/api/auth/google", "accounts.google.com", cfg.GoogleClientID, "8081", true},
		{"/api/auth/github", "github.com", cfg.GitHubClientID, "8081", true},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != 307 {
				t.Fatalf("status = %d, want 307", resp.StatusCode)
			}
			location := resp.Header.Get("Location")
			parsed, err := url.Parse(location)
			if err != nil {
				t.Fatalf("parse Location: %v", err)
			}
			if parsed.Host != tc.host {
				t.Errorf("provider host = %q, want %q", parsed.Host, tc.host)
			}
			query := parsed.Query()
			if query.Get("client_id") != tc.wantID {
				t.Errorf("client_id mismatch (got %q)", query.Get("client_id"))
			}
			callback, err := url.Parse(query.Get("redirect_uri"))
			if err != nil {
				t.Fatalf("parse redirect_uri: %v", err)
			}
			if callback.Port() != tc.wantPort {
				t.Errorf("redirect_uri port = %q, want %q", callback.Port(), tc.wantPort)
			}
			if query.Get("state") == "" {
				t.Error("state is empty")
			}
			if tc.wantCookie {
				found := false
				for _, cookie := range resp.Cookies() {
					if cookie.Name == "oauth_state" && cookie.Value != "" {
						found = true
					}
				}
				if !found {
					t.Error("oauth_state cookie missing or empty")
				}
			}
		})
	}
}
