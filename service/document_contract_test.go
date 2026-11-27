package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateDocumentSectionAcceptsOpaqueObjects(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "empty object", raw: `{}`},
		{name: "legacy shape", raw: `{"nodes":[],"edges":[]}`},
		{name: "unknown nested fields", raw: `{"nodes":[{"id":"1","x_future":{"deep":[1,2]}}],"x_view_future":true}`},
		{name: "padded object", raw: " \n" + `{"a":1}` + " \t"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := json.RawMessage(tc.raw)
			if appErr := validateDocumentSection("content", &payload); appErr != nil {
				t.Fatalf("expected payload to be accepted, got %v", appErr)
			}
			if string(payload) != tc.raw {
				t.Fatalf("payload was rewritten: got %q, want %q", string(payload), tc.raw)
			}
		})
	}

	var omitted *json.RawMessage
	if appErr := validateDocumentSection("content", omitted); appErr != nil {
		t.Fatalf("omitted content must stay valid: %v", appErr)
	}
}

func TestValidateDocumentSectionRejectsUnsafePayloads(t *testing.T) {
	oversized := `{"blob":"` + strings.Repeat("x", MaxDocumentSectionBytes) + `"}`
	cases := []struct {
		name    string
		raw     string
		message string
	}{
		{name: "array", raw: `[]`, message: "must be a JSON object"},
		{name: "scalar", raw: `"text"`, message: "must be a JSON object"},
		{name: "empty", raw: "   ", message: "must be a JSON object"},
		{name: "malformed", raw: `{"broken":`, message: "not valid JSON"},
		{name: "oversized", raw: oversized, message: "exceeds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := json.RawMessage(tc.raw)
			appErr := validateDocumentSection("view", &payload)
			if appErr == nil {
				t.Fatal("expected payload to be rejected")
			}
			if !strings.Contains(appErr.Message, "view") || !strings.Contains(appErr.Message, tc.message) {
				t.Fatalf("unexpected message %q", appErr.Message)
			}
			if appErr.HTTPStatus != 400 {
				t.Fatalf("expected 400, got %d", appErr.HTTPStatus)
			}
		})
	}
}
