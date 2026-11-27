package service

import (
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// allowedDiagramTypes mirrors the CHECK constraint on documents.diagram_type
// and the enum already used by CreateDocumentReq. Keeping it here lets PUT
// reject an invalid value before it reaches the database, without adding a
// column or changing the existing enum.
var allowedDiagramTypes = map[string]struct{}{
	"flowchart": {},
	"erd":       {},
	"usecase":   {},
	"sequence":  {},
	"mindmap":   {},
	"blank":     {},
}

func isValidDiagramType(value string) bool {
	_, ok := allowedDiagramTypes[value]
	return ok
}

// validateDiagramTypeUpdate only checks a supplied value. A nil pointer means
// the field was omitted (or JSON null), so the stored type is kept — the same
// contract as title/content/view on PUT.
func validateDiagramTypeUpdate(value *string) *pkg.AppError {
	if value == nil {
		return nil
	}
	if !isValidDiagramType(*value) {
		return pkg.ErrBadRequest.WithMessage("invalid diagram_type")
	}
	return nil
}
