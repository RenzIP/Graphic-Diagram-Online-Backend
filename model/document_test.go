package model

import (
	"encoding/json"
	"testing"
)

func TestJSONBPreservesUnknownProperties(t *testing.T) {
	raw := json.RawMessage(`{"nodes":[{"id":"1","x_future":{"deep":[1,2]}}],"x_view_future":true}`)
	value := JSONB(raw)

	stored, err := value.Value()
	if err != nil {
		t.Fatalf("Value failed: %v", err)
	}
	if string(stored.([]byte)) != string(raw) {
		t.Fatalf("stored bytes changed: %s", stored)
	}

	var scanned JSONB
	if err := scanned.Scan(stored); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if string(scanned) != string(raw) {
		t.Fatalf("scanned bytes changed: %s", scanned)
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("MarshalJSON failed: %v", err)
	}
	if string(encoded) != string(raw) {
		t.Fatalf("response bytes changed: %s", encoded)
	}

	var decoded JSONB
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("UnmarshalJSON failed: %v", err)
	}
	if string(decoded) != string(raw) {
		t.Fatalf("decoded bytes changed: %s", decoded)
	}
}
