package service

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// parseIfMatch accepts the revision forms already used by ETag clients:
// "7", W/"7", bare 7, a comma-separated list, and *. An empty header means
// the caller opted out of the check, preserving the legacy PUT contract.
func parseIfMatch(header string) ([]int, bool, *pkg.AppError) {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return nil, false, nil
	}
	if trimmed == "*" {
		return nil, true, nil
	}

	values := make([]int, 0, 1)
	for _, raw := range strings.Split(trimmed, ",") {
		token := strings.TrimSpace(raw)
		if token == "*" {
			return nil, true, nil
		}
		token = strings.TrimSpace(strings.TrimPrefix(token, "W/"))
		token = strings.Trim(token, `"`)
		version, err := strconv.Atoi(token)
		if err != nil || version < 0 {
			return nil, false, pkg.ErrBadRequest.WithMessage("invalid If-Match revision")
		}
		values = append(values, version)
	}
	if len(values) == 0 {
		return nil, false, pkg.ErrBadRequest.WithMessage("invalid If-Match revision")
	}
	return values, false, nil
}

// validateIfMatch returns a conflict only when the client supplied a revision
// and none of its accepted revisions matches the current document version.
func validateIfMatch(header string, currentVersion int) *pkg.AppError {
	expected, wildcard, appErr := parseIfMatch(header)
	if appErr != nil {
		return appErr
	}
	if wildcard || len(expected) == 0 {
		return nil
	}
	for _, version := range expected {
		if version == currentVersion {
			return nil
		}
	}
	return versionConflictError(expected[0], currentVersion)
}

func versionConflictError(expectedVersion, currentVersion int) *pkg.AppError {
	return pkg.ErrConflict.
		WithMessage(fmt.Sprintf("document changed since revision %d", expectedVersion)).
		WithDetails(map[string]any{
			"current_version":  currentVersion,
			"expected_version": expectedVersion,
		})
}

func uuidPtrEqual(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
