package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

type fakeSessionState struct {
	version int
	active  bool
	appErr  *pkg.AppError
}

func (f fakeSessionState) SessionState(context.Context, uuid.UUID) (int, bool, *pkg.AppError) {
	return f.version, f.active, f.appErr
}

func sessionToken(t *testing.T, secret, sub string, ver any, includeJTI bool) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":  sub,
		"iat":  time.Now().Unix(),
		"exp":  time.Now().Add(15 * time.Minute).Unix(),
		"role": "user",
	}
	if ver != nil {
		claims["ver"] = ver
	}
	if includeJTI {
		claims["jti"] = uuid.NewString()
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed
}

func TestAuth_SessionVersionRevocation(t *testing.T) {
	secret := "test-session-secret"
	sub := "1ce5b0ab-44be-4100-b5e8-548658cab427"

	newApp := func(state SessionStateChecker) *fiber.App {
		app := fiber.New()
		app.Use(Auth(secret, state))
		app.Get("/me", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"ok": true}) })
		return app
	}

	tests := []struct {
		name   string
		state  SessionStateChecker
		token  string
		status int
	}{
		{"valid version match", fakeSessionState{version: 2, active: true}, sessionToken(t, secret, sub, 2, true), 200},
		{"revoked token version", fakeSessionState{version: 3, active: true}, sessionToken(t, secret, sub, 2, true), 401},
		{"inactive account", fakeSessionState{version: 2, active: false}, sessionToken(t, secret, sub, 2, true), 401},
		{"missing jti", fakeSessionState{version: 0, active: true}, sessionToken(t, secret, sub, 0, false), 401},
		{"missing version when checker enabled", fakeSessionState{version: 0, active: true}, sessionToken(t, secret, sub, nil, true), 401},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			resp, err := newApp(tc.state).Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != tc.status {
				t.Fatalf("status=%d want=%d", resp.StatusCode, tc.status)
			}
		})
	}
}
