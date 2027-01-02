package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func newRateLimitTestApp(store RateLimitCounter, limit int, window time.Duration, fields []string) *fiber.App {
	app := fiber.New(fiber.Config{ProxyHeader: fiber.HeaderXForwardedFor})
	app.Post("/login", AuthRateLimit(AuthRateLimitOptions{
		Scope:            "login",
		Limit:            limit,
		Window:           window,
		Store:            store,
		IdentifierFields: fields,
	}), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})
	return app
}

func postLogin(t *testing.T, app *fiber.App, ip, body string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", ip)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp
}

func TestAuthRateLimit_PerIPAndPerIdentifier(t *testing.T) {
	store := NewMemoryRateLimitStore(nil)
	app := newRateLimitTestApp(store, 2, time.Minute, []string{"identifier"})

	bodyA := `{"identifier":"user-a","password":"x"}`
	bodyB := `{"identifier":"user-b","password":"x"}`

	// Same IP + same identifier: first two allowed, third blocked.
	for i := 0; i < 2; i++ {
		if resp := postLogin(t, app, "10.0.0.1", bodyA); resp.StatusCode != 200 {
			t.Fatalf("request %d: status=%d want=200", i+1, resp.StatusCode)
		}
	}
	blocked := postLogin(t, app, "10.0.0.1", bodyA)
	if blocked.StatusCode != 429 {
		t.Fatalf("third request: status=%d want=429", blocked.StatusCode)
	}
	if blocked.Header.Get("Retry-After") == "" {
		t.Fatal("429 response must set Retry-After")
	}
	if ra, err := strconv.Atoi(blocked.Header.Get("Retry-After")); err != nil || ra < 1 {
		t.Fatalf("Retry-After=%q is not a positive integer", blocked.Header.Get("Retry-After"))
	}

	// Same identifier from another IP is still blocked (identifier dimension).
	if resp := postLogin(t, app, "10.0.0.2", bodyA); resp.StatusCode != 429 {
		t.Fatalf("different IP same identifier: status=%d want=429", resp.StatusCode)
	}
	// Same IP with another identifier is still blocked (IP dimension).
	if resp := postLogin(t, app, "10.0.0.1", bodyB); resp.StatusCode != 429 {
		t.Fatalf("same IP different identifier: status=%d want=429", resp.StatusCode)
	}
	// Fresh IP + fresh identifier succeeds.
	if resp := postLogin(t, app, "10.0.0.3", bodyB); resp.StatusCode != 200 {
		t.Fatalf("fresh IP+identifier: status=%d want=200", resp.StatusCode)
	}
}

func TestAuthRateLimit_WindowResets(t *testing.T) {
	current := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	store := NewMemoryRateLimitStore(func() time.Time { return current })
	app := newRateLimitTestApp(store, 1, time.Minute, []string{"identifier"})
	body := `{"identifier":"user-a","password":"x"}`

	if resp := postLogin(t, app, "10.0.0.1", body); resp.StatusCode != 200 {
		t.Fatalf("first: status=%d want=200", resp.StatusCode)
	}
	if resp := postLogin(t, app, "10.0.0.1", body); resp.StatusCode != 429 {
		t.Fatalf("second: status=%d want=429", resp.StatusCode)
	}
	current = current.Add(61 * time.Second)
	if resp := postLogin(t, app, "10.0.0.1", body); resp.StatusCode != 200 {
		t.Fatalf("after window: status=%d want=200", resp.StatusCode)
	}
}

func TestAuthRateLimit_MalformedBodyStillLimitedByIP(t *testing.T) {
	store := NewMemoryRateLimitStore(nil)
	app := newRateLimitTestApp(store, 1, time.Minute, []string{"identifier"})

	if resp := postLogin(t, app, "10.0.0.9", `{bad json`); resp.StatusCode != 200 {
		t.Fatalf("first malformed: status=%d want=200 (handler decides body)", resp.StatusCode)
	}
	if resp := postLogin(t, app, "10.0.0.9", `{bad json`); resp.StatusCode != 429 {
		t.Fatalf("second malformed: status=%d want=429", resp.StatusCode)
	}
}

func TestAuthRateLimit_DisabledPassesThrough(t *testing.T) {
	app := newRateLimitTestApp(nil, 0, time.Minute, []string{"identifier"})
	for i := 0; i < 5; i++ {
		if resp := postLogin(t, app, "10.0.0.1", `{"identifier":"a"}`); resp.StatusCode != 200 {
			t.Fatalf("request %d: status=%d want=200 when limiter disabled", i+1, resp.StatusCode)
		}
	}
}
