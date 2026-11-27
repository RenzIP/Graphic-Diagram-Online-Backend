package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/RenzIP/Graphic-Diagram-Online/dto"
)

func TestParseIfMatchAcceptsLegacyAndETagForms(t *testing.T) {
	cases := []struct {
		name     string
		header   string
		expected []int
		wildcard bool
	}{
		{name: "omitted", header: "", expected: nil},
		{name: "bare revision", header: "7", expected: []int{7}},
		{name: "quoted ETag", header: `"7"`, expected: []int{7}},
		{name: "weak ETag", header: `W/"7"`, expected: []int{7}},
		{name: "list with match", header: `"6", "7"`, expected: []int{6, 7}},
		{name: "wildcard", header: "*", wildcard: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values, wildcard, appErr := parseIfMatch(tc.header)
			if appErr != nil {
				t.Fatalf("expected header %q to parse, got %v", tc.header, appErr)
			}
			if wildcard != tc.wildcard {
				t.Fatalf("wildcard = %v, want %v", wildcard, tc.wildcard)
			}
			if len(values) != len(tc.expected) {
				t.Fatalf("values = %v, want %v", values, tc.expected)
			}
			for i := range values {
				if values[i] != tc.expected[i] {
					t.Fatalf("values = %v, want %v", values, tc.expected)
				}
			}
		})
	}

	for _, header := range []string{"nope", `"x"`, "-1", `"7", broken`} {
		if _, _, appErr := parseIfMatch(header); appErr == nil || appErr.HTTPStatus != 400 {
			t.Fatalf("expected %q to be rejected with 400, got %v", header, appErr)
		}
	}
}

func TestValidateIfMatchMatchConflictAndOmitted(t *testing.T) {
	if appErr := validateIfMatch("", 12); appErr != nil {
		t.Fatalf("omitted If-Match must keep the legacy behavior: %v", appErr)
	}
	if appErr := validateIfMatch(`"12"`, 12); appErr != nil {
		t.Fatalf("matching revision must be accepted: %v", appErr)
	}
	if appErr := validateIfMatch(`W/"11", "12"`, 12); appErr != nil {
		t.Fatalf("a matching entry in a list must be accepted: %v", appErr)
	}
	if appErr := validateIfMatch("*", 12); appErr != nil {
		t.Fatalf("wildcard must be accepted: %v", appErr)
	}

	appErr := validateIfMatch(`"11"`, 12)
	if appErr == nil {
		t.Fatal("expected a stale revision to conflict")
	}
	if appErr.HTTPStatus != 409 || appErr.Code != "CONFLICT" {
		t.Fatalf("expected 409 CONFLICT, got %d %s", appErr.HTTPStatus, appErr.Code)
	}
	if !strings.Contains(appErr.Message, "11") {
		t.Fatalf("conflict message should name the expected revision: %s", appErr.Message)
	}
	details, ok := appErr.Details.(map[string]any)
	if !ok || details["expected_version"] != 11 || details["current_version"] != 12 {
		t.Fatalf("conflict details missing both revisions: %#v", appErr.Details)
	}

	encoded, err := json.Marshal(appErr)
	if err != nil {
		t.Fatalf("conflict error must be serializable: %v", err)
	}
	if !strings.Contains(string(encoded), `"current_version":12`) {
		t.Fatalf("API conflict payload lost current_version: %s", encoded)
	}
}

func TestUpdateDocumentReqIfMatchIsHeaderOnly(t *testing.T) {
	var req dto.UpdateDocumentReq
	if err := json.Unmarshal([]byte(`{"title":"x","if_match":"99"}`), &req); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if req.IfMatch != "" {
		t.Fatalf("If-Match must never come from the JSON body, got %q", req.IfMatch)
	}
	if req.Title == nil || *req.Title != "x" {
		t.Fatalf("legacy body fields must still decode: %#v", req.Title)
	}
}
