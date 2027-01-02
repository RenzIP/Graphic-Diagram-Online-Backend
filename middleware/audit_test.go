package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
)

type captureAudit struct {
	entries []*model.AuditLog
}

func (c *captureAudit) Log(_ context.Context, entry *model.AuditLog) error {
	c.entries = append(c.entries, entry)
	return nil
}

func auditTestApp(capture *captureAudit) *fiber.App {
	app := fiber.New()
	app.Use(RequestID())
	app.Use(func(c *fiber.Ctx) error {
		if c.Get("X-Test-User") != "" {
			c.Locals("userId", uuid.MustParse("00000000-0000-0000-0000-00000000e201"))
			c.Locals("role", "owner")
			c.Locals("username", "gradiol_e2e")
		}
		return c.Next()
	})
	app.Use(Audit(capture))
	app.Post("/api/documents/:id/comments", func(c *fiber.Ctx) error { return c.SendStatus(201) })
	app.Get("/api/workspaces", func(c *fiber.Ctx) error { return c.SendStatus(200) })
	app.Get("/api/private", func(c *fiber.Ctx) error { return c.SendStatus(401) })
	app.Get("/api/admin/users", func(c *fiber.Ctx) error { return c.SendStatus(403) })
	app.Post("/api/auth/login", func(c *fiber.Ctx) error { return c.SendStatus(401) })
	app.Get("/api/limited", func(c *fiber.Ctx) error { return c.SendStatus(429) })
	return app
}

func TestAuditMiddleware_RecordsMutationsAndDenials(t *testing.T) {
	capture := &captureAudit{}
	app := auditTestApp(capture)

	// Clean read is not audited.
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/workspaces", nil))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("GET /api/workspaces: resp=%v err=%v", resp, err)
	}
	if len(capture.entries) != 0 {
		t.Fatalf("clean GET should not be audited, got %d entries", len(capture.entries))
	}

	// Successful mutation is audited with actor and normalized route.
	req := httptest.NewRequest(http.MethodPost, "/api/documents/doc-1/comments", strings.NewReader(`{"body":"rahasia-jangan-dicatat"}`))
	req.Header.Set("X-Test-User", "1")
	req.Header.Set("Content-Type", "application/json")
	if resp, err = app.Test(req); err != nil || resp.StatusCode != 201 {
		t.Fatalf("POST comment: resp=%v err=%v", resp, err)
	}
	if len(capture.entries) != 1 {
		t.Fatalf("want 1 audit entry, got %d", len(capture.entries))
	}
	entry := capture.entries[0]
	if entry.Action != "data.mutation" || entry.Result != "success" {
		t.Fatalf("unexpected action/result: %s/%s", entry.Action, entry.Result)
	}
	if entry.ActorID == nil || entry.ActorID.String() != "00000000-0000-0000-0000-00000000e201" || entry.ActorRole != "owner" {
		t.Fatalf("actor missing: %#v", entry)
	}
	if entry.ObjectType != "documents/:id/comments" || entry.ObjectID != "doc-1" {
		t.Fatalf("unexpected object: %s / %s", entry.ObjectType, entry.ObjectID)
	}
	if entry.RequestID == "" {
		t.Fatal("request_id must be set")
	}
	var meta map[string]any
	if err := json.Unmarshal(entry.Metadata, &meta); err != nil {
		t.Fatalf("metadata invalid: %v", err)
	}
	if meta["method"] != "POST" || meta["path"] != "/api/documents/doc-1/comments" {
		t.Fatalf("unexpected metadata: %#v", meta)
	}
	if strings.Contains(string(entry.Metadata), "rahasia-jangan-dicatat") {
		t.Fatalf("request body leaked into audit metadata: %s", entry.Metadata)
	}

	// 401, 403, 429 are audited; login failures are handled by the auth handler.
	checks := []struct {
		method string
		path   string
		action string
		result string
	}{
		{http.MethodGet, "/api/private", "access.unauthorized", "denied"},
		{http.MethodGet, "/api/admin/users", "access.denied", "denied"},
		{http.MethodGet, "/api/limited", "security.rate_limited", "blocked"},
	}
	for _, tc := range checks {
		before := len(capture.entries)
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("X-Test-User", "1")
		_, _ = app.Test(req)
		if len(capture.entries) != before+1 {
			t.Fatalf("%s: expected audit entry", tc.path)
		}
		got := capture.entries[len(capture.entries)-1]
		if got.Action != tc.action || got.Result != tc.result {
			t.Fatalf("%s: got %s/%s want %s/%s", tc.path, got.Action, got.Result, tc.action, tc.result)
		}
		if got.ActorID == nil {
			t.Fatalf("%s: actor must be recorded", tc.path)
		}
	}

	before := len(capture.entries)
	_, _ = app.Test(httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`)))
	if len(capture.entries) != before {
		t.Fatal("generic middleware must not duplicate auth.login failure events")
	}
}
