package pkg

import "fmt"

// AppError is the standardized error type for the application.
// Services return AppError; handlers use WriteError to send JSON response.
type AppError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Details    any    `json:"details,omitempty"`
	HTTPStatus int    `json:"-"`
	// Cause menyimpan pesan kesalahan internal untuk log server saja.
	// Tidak pernah diserialisasi ke respons klien.
	Cause string `json:"-"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// WithMessage returns a copy of the error with a custom message.
func (e *AppError) WithMessage(msg string) *AppError {
	return &AppError{
		Code:       e.Code,
		Message:    msg,
		HTTPStatus: e.HTTPStatus,
		Cause:      e.Cause,
	}
}

// WithDetails returns a copy of the error with field-level details.
func (e *AppError) WithDetails(details any) *AppError {
	return &AppError{
		Code:       e.Code,
		Message:    e.Message,
		Details:    details,
		HTTPStatus: e.HTTPStatus,
		Cause:      e.Cause,
	}
}

// WithCause attaches an internal cause for server-side logging. The cause is
// never included in HTTP responses.
func (e *AppError) WithCause(err error) *AppError {
	copyErr := *e
	if err != nil {
		copyErr.Cause = err.Error()
	}
	return &copyErr
}

// Pre-defined errors matching API contract from docs/spec/03-api-contract.json
var (
	ErrBadRequest    = &AppError{Code: "BAD_REQUEST", Message: "Malformed request", HTTPStatus: 400}
	ErrUnauthorized  = &AppError{Code: "UNAUTHORIZED", Message: "Missing or invalid authentication", HTTPStatus: 401}
	ErrForbidden     = &AppError{Code: "FORBIDDEN", Message: "Insufficient permissions", HTTPStatus: 403}
	ErrNotFound      = &AppError{Code: "NOT_FOUND", Message: "Resource not found", HTTPStatus: 404}
	ErrConflict      = &AppError{Code: "CONFLICT", Message: "Resource already exists", HTTPStatus: 409}
	ErrUnprocessable = &AppError{Code: "UNPROCESSABLE", Message: "Validation failed", HTTPStatus: 422}
	ErrRateLimited   = &AppError{Code: "RATE_LIMITED", Message: "Too many requests. Please try again later.", HTTPStatus: 429}
	ErrInternal      = &AppError{Code: "INTERNAL_ERROR", Message: "An unexpected error occurred", HTTPStatus: 500}
)
