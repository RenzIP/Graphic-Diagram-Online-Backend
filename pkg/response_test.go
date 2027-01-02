package pkg

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func errorTestApp(appErr *AppError) *fiber.App {
	app := fiber.New()
	app.Get("/err", func(c *fiber.Ctx) error {
		return WriteError(c, appErr)
	})
	return app
}

func requestErrorBody(t *testing.T, app *fiber.App) (int, string) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/err", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestWriteError_InternalErrorNeverLeaksDetailsOrCause(t *testing.T) {
	secret := "pq: relation user_profiles does not exist; detail=internal-only"
	appErr := ErrInternal.
		WithMessage("database error").
		WithDetails(secret).
		WithCause(errors.New(secret))

	status, body := requestErrorBody(t, errorTestApp(appErr))
	if status != 500 {
		t.Fatalf("status=%d want=500", status)
	}
	if strings.Contains(body, secret) || strings.Contains(body, "does not exist") || strings.Contains(body, "details") || strings.Contains(body, "cause") {
		t.Fatalf("500 response leaked internal details: %s", body)
	}
	if !strings.Contains(body, `"code":"INTERNAL_ERROR"`) {
		t.Fatalf("500 response lost error code: %s", body)
	}
}

func TestWriteError_ValidationDetailsRemainAvailable(t *testing.T) {
	appErr := ErrUnprocessable.WithMessage("validation failed").WithDetails("email must be a valid email")
	status, body := requestErrorBody(t, errorTestApp(appErr))
	if status != 422 {
		t.Fatalf("status=%d want=422", status)
	}
	if !strings.Contains(body, `"details":"email must be a valid email"`) {
		t.Fatalf("422 validation details missing: %s", body)
	}
}

func TestWriteError_ConflictDetailsRemainAvailable(t *testing.T) {
	appErr := ErrConflict.WithMessage("document changed since revision 1").WithDetails(map[string]any{
		"expected_version": 1,
		"current_version":  2,
	})
	status, body := requestErrorBody(t, errorTestApp(appErr))
	if status != 409 {
		t.Fatalf("status=%d want=409", status)
	}
	if !strings.Contains(body, `"current_version":2`) || !strings.Contains(body, `"expected_version":1`) {
		t.Fatalf("409 conflict details missing: %s", body)
	}
}

func TestWriteError_UnauthorizedDoesNotExposeDetails(t *testing.T) {
	appErr := ErrUnauthorized.WithDetails("internal token error")
	status, body := requestErrorBody(t, errorTestApp(appErr))
	if status != 401 {
		t.Fatalf("status=%d want=401", status)
	}
	if strings.Contains(body, "internal token error") || strings.Contains(body, "details") {
		t.Fatalf("401 response leaked details: %s", body)
	}
}
