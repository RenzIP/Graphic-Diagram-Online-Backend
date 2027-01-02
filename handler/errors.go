package handler

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// handleError writes an AppError as a JSON response.
// If the error is nil, it writes a generic 500. Internal error details are
// logged server-side with the request id and never sent to the client.
func handleError(c *fiber.Ctx, appErr *pkg.AppError) error {
	if appErr == nil {
		appErr = pkg.ErrInternal
	}
	if appErr.HTTPStatus >= 500 {
		reqID, _ := c.Locals("requestId").(string)
		userID, _ := c.Locals("userId").(uuid.UUID)
		userStr := ""
		if userID != uuid.Nil {
			userStr = userID.String()
		}
		log.Printf("[ERROR] request_id=%s method=%s path=%s status=%d code=%s user_id=%s cause=%q",
			reqID, c.Method(), c.Path(), appErr.HTTPStatus, appErr.Code, userStr, appErr.Cause)
	}
	return pkg.WriteError(c, appErr)
}
