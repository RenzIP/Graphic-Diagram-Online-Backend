package pkg

import "github.com/gofiber/fiber/v2"

// WriteSuccess sends a JSON response with the given status code and data.
func WriteSuccess(c *fiber.Ctx, status int, data any) error {
	return c.Status(status).JSON(data)
}

// detailsAllowed returns true only for client-safe structured details. Internal
// errors (5xx) and auth/not-found responses never expose details.
func detailsAllowed(status int) bool {
	switch status {
	case 400, 409, 422:
		return true
	default:
		return false
	}
}

// WriteError sends a standardized error JSON response.
func WriteError(c *fiber.Ctx, err *AppError) error {
	payload := fiber.Map{
		"code":    err.Code,
		"message": err.Message,
	}
	if err.Details != nil && detailsAllowed(err.HTTPStatus) {
		payload["details"] = err.Details
	}
	return c.Status(err.HTTPStatus).JSON(payload)
}

// WritePaginated sends a paginated JSON response matching the API contract:
// { data: [...], meta: { page, per_page, total, total_pages } }
func WritePaginated(c *fiber.Ctx, data any, page, perPage, total int) error {
	totalPages := 0
	if perPage > 0 {
		totalPages = (total + perPage - 1) / perPage
	}
	return c.JSON(fiber.Map{
		"data": data,
		"meta": fiber.Map{
			"page":        page,
			"per_page":    perPage,
			"total":       total,
			"total_pages": totalPages,
		},
	})
}
