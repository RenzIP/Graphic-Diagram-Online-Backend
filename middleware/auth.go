package middleware

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// SessionStateChecker verifies that a token's version matches the user's
// current token_version and that the account is still active.
type SessionStateChecker interface {
	SessionState(ctx context.Context, userID uuid.UUID) (tokenVersion int, active bool, appErr *pkg.AppError)
}

// Auth returns a Fiber middleware that validates self-signed HS256 JWT tokens.
// On success, it sets ctx.Locals("userId") to the UUID from the `sub` claim
// and ctx.Locals("email") if present. When a SessionStateChecker is provided,
// the token's jti/ver claims are required and checked against current state.
func Auth(jwtSecret string, checkers ...SessionStateChecker) fiber.Handler {
	var checker SessionStateChecker
	if len(checkers) > 0 {
		checker = checkers[0]
	}
	return func(c *fiber.Ctx) error {
		// Extract the Bearer token from the Authorization header
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("missing Authorization header"))
		}

		parts := strings.SplitN(authHeader, " ", 2)
		// Terima dua format: "Bearer <token>" (standar frontend) maupun
		// token mentah <token> (Swagger UI apiKey / curl manual).
		var tokenStr string
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			tokenStr = parts[1]
		} else if len(parts) == 1 && parts[0] != "" {
			tokenStr = parts[0]
		} else {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("invalid Authorization header format"))
		}

		// Parse and validate the JWT — HS256 only
		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return []byte(jwtSecret), nil
		})
		if err != nil || !token.Valid {
			log.Printf("[Auth] JWT validation failed: %v", err)
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("invalid or expired token"))
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("invalid token claims"))
		}

		// Extract user ID from the `sub` claim
		sub, ok := claims["sub"].(string)
		if !ok || sub == "" {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("missing sub claim in token"))
		}

		userID, err := uuid.Parse(sub)
		if err != nil {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("invalid user ID in token"))
		}

		// Every session token must carry a unique session id (jti).
		jti, _ := claims["jti"].(string)
		if strings.TrimSpace(jti) == "" {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("missing jti claim"))
		}

		// Token version is mandatory when a session state checker is configured.
		version := 0
		rawVersion, hasVersion := claims["ver"]
		if hasVersion {
			switch v := rawVersion.(type) {
			case float64:
				version = int(v)
			case int:
				version = v
			default:
				return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("invalid token version claim"))
			}
		}
		if checker != nil {
			if !hasVersion {
				return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("missing token version claim"))
			}
			expected, active, appErr := checker.SessionState(c.UserContext(), userID)
			if appErr != nil || !active || expected != version {
				log.Printf("[Auth] session rejected user_id=%s reason=revoked_or_inactive", userID)
				return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("session is no longer valid"))
			}
		}

		// Set user context for downstream handlers
		c.Locals("userId", userID)

		// Optionally extract email if present
		if email, ok := claims["email"].(string); ok {
			c.Locals("email", email)
		}

		// Extract role if present
		if role, ok := claims["role"].(string); ok {
			c.Locals("role", role)
		}
		if username, ok := claims["username"].(string); ok {
			c.Locals("username", username)
		}

		return c.Next()
	}
}

// GetUserID extracts the authenticated user's UUID from ctx.Locals.
// Returns uuid.Nil if not set (should not happen behind Auth middleware).
func GetUserID(c *fiber.Ctx) uuid.UUID {
	if id, ok := c.Locals("userId").(uuid.UUID); ok {
		return id
	}
	return uuid.Nil
}

// GetRole extracts the authenticated user's role from ctx.Locals.
func GetRole(c *fiber.Ctx) string {
	if role, ok := c.Locals("role").(string); ok {
		return role
	}
	return ""
}

// RequireRole returns a middleware that restricts access to specific roles.
// It assumes Auth middleware has already run and populated ctx.Locals("role").
func RequireRole(allowedRoles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userRole := GetRole(c)
		if userRole == "" {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("missing role information"))
		}

		for _, allowed := range allowedRoles {
			if strings.EqualFold(userRole, allowed) {
				return c.Next()
			}
		}

		return pkg.WriteError(c, pkg.ErrForbidden.WithMessage("you do not have permission to perform this action"))
	}
}
