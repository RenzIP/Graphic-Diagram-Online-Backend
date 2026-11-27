package dto

import (
	"encoding/json"
	"testing"
)

func TestDocumentVersionRespIncludesContentAndView(t *testing.T) {
	version := DocumentVersionResp{
		ID:      "v1",
		Version: 7,
		Content: json.RawMessage(`{"nodes":[{"id":"n1"}],"edges":[]}`),
		View:    json.RawMessage(`{"positions":{"n1":{"x":321,"y":654}}}`),
	}

	encoded, err := json.Marshal(version)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded struct {
		Content json.RawMessage `json:"content"`
		View    json.RawMessage `json:"view"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if string(decoded.Content) != string(version.Content) {
		t.Fatalf("content missing or changed: %s", decoded.Content)
	}
	if string(decoded.View) != string(version.View) {
		t.Fatalf("view missing or changed: %s", decoded.View)
	}
}

func TestDocumentVersionListRespKeepsLegacyEnvelope(t *testing.T) {
	list := DocumentVersionListResp{Data: []DocumentVersionResp{{Version: 1}}}
	encoded, err := json.Marshal(list)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if string(encoded) == "" || encoded[0] != '{' {
		t.Fatalf("expected object envelope, got %s", encoded)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if _, ok := decoded["data"]; !ok {
		t.Fatalf("legacy data envelope missing: %s", encoded)
	}
}
