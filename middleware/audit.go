package middleware

import (
	"context"
	"encoding/json"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
)

// AuditWriter persists audit log entries. Satisfied by *repository.AuditRepo.
type AuditWriter interface {
	Log(ctx context.Context, entry *model.AuditLog) error
}

// Audit records access denials (401/403), rate-limit responses (429), and
// successful mutating requests (POST/PUT/PATCH/DELETE) with actor, route,
// request id, IP, and result. Request bodies/headers are never recorded.
func Audit(writer AuditWriter) fiber.Handler {
	return func(c *fiber.Ctx) error {
		err := c.Next()
		if writer == nil {
			return err
		}

		status := c.Response().StatusCode()
		method := c.Method()
		path := c.Path()
		switch method {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			// read-only: only denials/rate limits are audited below
		}

		isLoginOrRegister := path == "/login" || path == "/register" ||
			path == "/api/login" || path == "/api/register" ||
			path == "/api/auth/login" || path == "/api/auth/register"
		isAuthHandled := isLoginOrRegister || path == "/api/auth/refresh" || path == "/api/auth/logout" || path == "/logout"

		switch {
		case status == fiber.StatusTooManyRequests:
			writeAudit(c, writer, "security.rate_limited", "route", normalizeAuditPath(c), "blocked", map[string]any{
				"method": method, "path": path, "status": status,
			})
		case status == fiber.StatusUnauthorized && !isAuthHandled:
			writeAudit(c, writer, "access.unauthorized", "route", normalizeAuditPath(c), "denied", map[string]any{
				"method": method, "path": path, "status": status,
			})
		case status == fiber.StatusForbidden && !isAuthHandled:
			writeAudit(c, writer, "access.denied", "route", normalizeAuditPath(c), "denied", map[string]any{
				"method": method, "path": path, "status": status,
			})
		case isMutatingMethod(method) && status >= 200 && status < 400 && !isAuthHandled:
			writeAudit(c, writer, "data.mutation", normalizeAuditPath(c), auditObjectID(c), "success", map[string]any{
				"method": method, "path": path, "status": status,
			})
		}
		return err
	}
}

func isMutatingMethod(method string) bool {
	switch method {
	case fiber.MethodPost, fiber.MethodPut, fiber.MethodPatch, fiber.MethodDelete:
		return true
	default:
		return false
	}
}

func auditObjectID(c *fiber.Ctx) string {
	for _, key := range []string{"id", "documentId", "userId"} {
		if value := strings.TrimSpace(c.Params(key)); value != "" {
			return value
		}
	}
	return ""
}

func normalizeAuditPath(c *fiber.Ctx) string {
	parts := strings.Split(strings.Trim(c.Path(), "/"), "/")
	if len(parts) > 0 && parts[0] == "api" {
		parts = parts[1:]
	}
	paramIDs := map[string]bool{}
	for _, key := range []string{"id", "documentId", "userId"} {
		if value := c.Params(key); value != "" {
			paramIDs[value] = true
		}
	}
	for i, part := range parts {
		if paramIDs[part] {
			parts[i] = ":id"
			continue
		}
		if _, err := uuid.Parse(part); err == nil {
			parts[i] = ":id"
		}
	}
	return strings.Join(parts, "/")
}

func writeAudit(c *fiber.Ctx, writer AuditWriter, action, objectType, objectID, result string, metadata map[string]any) {
	actorID, _ := c.Locals("userId").(uuid.UUID)
	var actor *uuid.UUID
	if actorID != uuid.Nil {
		id := actorID
		actor = &id
	}
	role, _ := c.Locals("role").(string)
	label, _ := c.Locals("username").(string)
	reqID, _ := c.Locals("requestId").(string)

	meta := model.JSONB(`{}`)
	if metadata != nil {
		if raw, err := json.Marshal(metadata); err == nil {
			meta = model.JSONB(raw)
		}
	}

	entry := &model.AuditLog{
		ActorID:    actor,
		ActorRole:  role,
		ActorLabel: label,
		Action:     action,
		ObjectType: objectType,
		ObjectID:   objectID,
		Result:     result,
		IP:         c.IP(),
		RequestID:  reqID,
		Metadata:   meta,
	}
	if err := writer.Log(context.Background(), entry); err != nil {
		log.Printf("[AUDIT] write failed action=%s request_id=%s: %v", action, reqID, err)
	}
}
