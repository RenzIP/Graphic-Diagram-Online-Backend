package service

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// MaxDocumentSectionBytes caps one opaque content/view payload. It is well
// above any realistic diagram but prevents unbounded JSON from being stored.
const MaxDocumentSectionBytes = 2 << 20 // 2 MiB, below Fiber's default body limit

// validateDocumentSection checks that an opaque payload is a JSON object of a
// safe size. The original bytes are never normalized or rewritten, so nested
// properties the server does not know about survive the round trip untouched.
// A nil pointer means the field was omitted (or JSON null) and is left alone.
func validateDocumentSection(name string, raw *json.RawMessage) *pkg.AppError {
	if raw == nil {
		return nil
	}

	trimmed := bytes.TrimSpace(*raw)
	if len(trimmed) == 0 {
		return pkg.ErrBadRequest.WithMessage(name + " must be a JSON object")
	}
	if len(trimmed) > MaxDocumentSectionBytes {
		return pkg.ErrBadRequest.WithMessage(fmt.Sprintf("%s exceeds %d bytes", name, MaxDocumentSectionBytes))
	}
	if !json.Valid(trimmed) {
		return pkg.ErrBadRequest.WithMessage(name + " is not valid JSON")
	}
	if trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return pkg.ErrBadRequest.WithMessage(name + " must be a JSON object")
	}
	return nil
}
