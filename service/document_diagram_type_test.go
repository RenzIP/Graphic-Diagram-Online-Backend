package service

import (
	"testing"
)

func TestDiagramTypeUpdateAcceptsExistingEnumOnly(t *testing.T) {
	for _, value := range []string{"flowchart", "erd", "usecase", "sequence", "mindmap", "blank"} {
		if !isValidDiagramType(value) {
			t.Fatalf("%q must be accepted", value)
		}
		if appErr := validateDiagramTypeUpdate(&value); appErr != nil {
			t.Fatalf("%q must pass validation, got %v", value, appErr)
		}
	}

	for _, value := range []string{"", "gantt", "Flowchart", "flowchart "} {
		if isValidDiagramType(value) {
			t.Fatalf("%q must be rejected", value)
		}
		appErr := validateDiagramTypeUpdate(&value)
		if appErr == nil || appErr.HTTPStatus != 400 {
			t.Fatalf("%q must be rejected with 400, got %v", value, appErr)
		}
	}
}

func TestDiagramTypeUpdateOmittedKeepsStoredValue(t *testing.T) {
	if appErr := validateDiagramTypeUpdate(nil); appErr != nil {
		t.Fatalf("an omitted diagram_type must not be validated as a change: %v", appErr)
	}
}
