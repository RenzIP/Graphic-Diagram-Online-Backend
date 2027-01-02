package handler

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/RenzIP/Graphic-Diagram-Online/middleware"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

func TestHandleError_LogsInternalCauseWithRequestID(t *testing.T) {
	var buf bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(oldWriter)

	app := fiber.New()
	app.Use(middleware.RequestID())
	app.Get("/boom", func(c *fiber.Ctx) error {
		return handleError(c, pkg.ErrInternal.WithMessage("database error").WithCause(errors.New("pq: relation secret_table does not exist")))
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/boom", nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 500 {
		t.Fatalf("status=%d want=500", resp.StatusCode)
	}
	if strings.Contains(string(body), "secret_table") || strings.Contains(string(body), "details") {
		t.Fatalf("response leaked internal cause: %s", string(body))
	}
	logged := buf.String()
	if !strings.Contains(logged, "request_id=") || !strings.Contains(logged, "secret_table") {
		t.Fatalf("server log must contain request_id and cause, got: %s", logged)
	}
}
