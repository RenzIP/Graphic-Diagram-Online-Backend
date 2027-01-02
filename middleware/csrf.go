package middleware

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// OriginGuard protects cookie-authenticated state-changing endpoints (refresh,
// logout) against CSRF. Requests that authenticate explicitly via an
// Authorization header or a refresh_token in the JSON body are not ambient
// browser credentials and are allowed through. Otherwise the Origin (or
// Referer fallback) must match one of the allowed origins.
func OriginGuard(allowedOrigins string) fiber.Handler {
	allowed := parseOriginList(allowedOrigins)
	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			return c.Next()
		}

		// Explicit Authorization header (Bearer) is not sent automatically by
		// cross-site forms and cannot be forged without CORS approval.
		if strings.TrimSpace(c.Get("Authorization")) != "" {
			return c.Next()
		}
		// Explicit refresh_token in JSON body is also not ambient authority.
		if bodyHasRefreshToken(c.Body()) {
			return c.Next()
		}

		origin := strings.TrimSpace(c.Get("Origin"))
		if origin == "" {
			origin = originFromReferer(c.Get("Referer"))
		}
		if origin == "" || !isAllowedOrigin(origin, allowed) {
			return pkg.WriteError(c, pkg.ErrForbidden.WithMessage("CSRF validation failed"))
		}
		return c.Next()
	}
}

func parseOriginList(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		origin := normalizeOrigin(strings.TrimSpace(part))
		if origin != "" {
			out[origin] = struct{}{}
		}
	}
	return out
}

func normalizeOrigin(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func originFromReferer(referer string) string {
	if strings.TrimSpace(referer) == "" {
		return ""
	}
	u, err := url.Parse(referer)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func isAllowedOrigin(origin string, allowed map[string]struct{}) bool {
	normalized := normalizeOrigin(origin)
	if normalized == "" {
		return false
	}
	_, ok := allowed[normalized]
	return ok
}

func bodyHasRefreshToken(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	value, ok := payload["refresh_token"].(string)
	return ok && strings.TrimSpace(value) != ""
}
