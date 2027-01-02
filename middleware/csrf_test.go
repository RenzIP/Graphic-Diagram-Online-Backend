package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func csrfTestApp() *fiber.App {
	app := fiber.New()
	guard := OriginGuard("http://localhost:3002, https://app.example.test")
	app.Post("/refresh", guard, func(c *fiber.Ctx) error { return c.SendStatus(200) })
	app.Post("/logout", guard, func(c *fiber.Ctx) error { return c.SendStatus(200) })
	app.Get("/me", guard, func(c *fiber.Ctx) error { return c.SendStatus(200) })
	return app
}

func csrfRequest(t *testing.T, app *fiber.App, method, path, body string, headers map[string]string) int {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestOriginGuard_CookieCSRF(t *testing.T) {
	app := csrfTestApp()

	cases := []struct {
		name    string
		method  string
		path    string
		body    string
		headers map[string]string
		want    int
	}{
		{"missing origin on cookie refresh", http.MethodPost, "/refresh", `{}`, nil, 403},
		{"evil origin on cookie refresh", http.MethodPost, "/refresh", `{}`, map[string]string{"Origin": "https://evil.example"}, 403},
		{"allowed origin refresh", http.MethodPost, "/refresh", `{}`, map[string]string{"Origin": "http://localhost:3002"}, 200},
		{"allowed referer logout", http.MethodPost, "/logout", `{}`, map[string]string{"Referer": "https://app.example.test/settings"}, 200},
		{"evil referer logout", http.MethodPost, "/logout", `{}`, map[string]string{"Referer": "https://evil.example/x"}, 403},
		{"origin case-insensitive", http.MethodPost, "/refresh", `{}`, map[string]string{"Origin": "HTTPS://APP.EXAMPLE.TEST"}, 200},
		{"body refresh token without origin", http.MethodPost, "/refresh", `{"refresh_token":"opaque-token"}`, nil, 200},
		{"bearer logout without origin", http.MethodPost, "/logout", `{}`, map[string]string{"Authorization": "Bearer token"}, 200},
		{"GET is not state-changing", http.MethodGet, "/me", ``, nil, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := csrfRequest(t, app, tc.method, tc.path, tc.body, tc.headers); got != tc.want {
				t.Fatalf("status=%d want=%d", got, tc.want)
			}
		})
	}
}
