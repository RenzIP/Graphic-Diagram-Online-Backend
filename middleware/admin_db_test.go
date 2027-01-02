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
)

type fakeAdminSource struct {
	role   string
	status string
	found  bool
	err    error
	calls  int
}

func (f *fakeAdminSource) AdminAccess(context.Context, uuid.UUID) (string, string, bool, error) {
	f.calls++
	return f.role, f.status, f.found, f.err
}

func adminTestToken(t *testing.T, secret, sub, role string, includeRole bool) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub": sub,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
		"jti": "11111111-2222-4333-8444-555555555555",
		"ver": 0,
	}
	if includeRole {
		claims["role"] = role
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	value, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("tandatangani token uji: %v", err)
	}
	return value
}

func TestRequireDBAdminRevokesImmediately(t *testing.T) {
	secret := "dev-secret-change-me"
	sub := "00000000-0000-0000-0000-00000000e210"

	tests := []struct {
		name          string
		auth          string
		dbRole        string
		dbStatus      string
		found         bool
		workspaceRole string
		want          int
	}{
		{"tanpa token", "", "", "", false, "", 401},
		{"token rusak", "not-a-token", "admin", "active", true, "", 401},
		{"tanpa klaim peran", adminTestToken(t, secret, sub, "admin", false), "admin", "active", true, "", 401},
		{"token user tetapi DB admin", adminTestToken(t, secret, sub, "user", true), "admin", "active", true, "", 200},
		{"token admin tetapi DB user", adminTestToken(t, secret, sub, "admin", true), "user", "active", true, "", 403},
		{"admin dinonaktifkan", adminTestToken(t, secret, sub, "admin", true), "admin", "inactive", true, "", 403},
		{"admin dihapus", adminTestToken(t, secret, sub, "admin", true), "", "", false, "", 401},
		{"pemilik workspace bukan admin", adminTestToken(t, secret, sub, "admin", true), "user", "active", true, "owner", 403},
		{"editor workspace bukan admin", adminTestToken(t, secret, sub, "admin", true), "user", "active", true, "editor", 403},
		{"viewer workspace bukan admin", adminTestToken(t, secret, sub, "admin", true), "user", "active", true, "viewer", 403},
		{"admin global tetap admin", adminTestToken(t, secret, sub, "admin", true), "admin", "active", true, "viewer", 200},
		{"admin aktif", adminTestToken(t, secret, sub, "admin", true), "admin", "active", true, "", 200},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			source := &fakeAdminSource{role: tc.dbRole, status: tc.dbStatus, found: tc.found}
			app := fiber.New()
			app.Use(Auth(secret))
			app.Use(func(c *fiber.Ctx) error {
				if tc.workspaceRole != "" {
					c.Locals("workspaceRole", tc.workspaceRole)
				}
				return c.Next()
			})
			app.Use(RequireDBAdmin(source))
			app.Get("/api/admin/overview", func(c *fiber.Ctx) error {
				return c.SendStatus(fiber.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, ingin %d", resp.StatusCode, tc.want)
			}
			if tc.want == 200 && source.calls != 1 {
				t.Fatalf("peran harus dibaca dari DB setiap permintaan, calls=%d", source.calls)
			}
		})
	}
}

func TestRequireDBAdminFailClosed(t *testing.T) {
	source := &fakeAdminSource{err: context.DeadlineExceeded}
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("userId", uuid.MustParse("00000000-0000-0000-0000-00000000e210"))
		c.Locals("role", "admin")
		return c.Next()
	})
	app.Use(RequireDBAdmin(source))
	app.Get("/api/admin/overview", func(c *fiber.Ctx) error { return c.SendStatus(200) })

	req := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 500 {
		t.Fatalf("gagal membaca DB harus ditolak, status=%d", resp.StatusCode)
	}
}
