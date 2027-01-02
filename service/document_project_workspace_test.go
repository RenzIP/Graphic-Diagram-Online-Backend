package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
)

func TestEnsureProjectInWorkspace(t *testing.T) {
	wsA := uuid.New()
	wsB := uuid.New()

	if appErr := ensureProjectInWorkspace(nil, wsA); appErr == nil || appErr.HTTPStatus != 404 {
		t.Fatalf("nil project: want 404, got %#v", appErr)
	}

	same := &model.Project{ID: uuid.New(), WorkspaceID: wsA}
	if appErr := ensureProjectInWorkspace(same, wsA); appErr != nil {
		t.Fatalf("same workspace must be accepted, got %v", appErr)
	}

	cross := &model.Project{ID: uuid.New(), WorkspaceID: wsB}
	if appErr := ensureProjectInWorkspace(cross, wsA); appErr == nil || appErr.HTTPStatus != 403 {
		t.Fatalf("cross-workspace project: want 403, got %#v", appErr)
	}
}
