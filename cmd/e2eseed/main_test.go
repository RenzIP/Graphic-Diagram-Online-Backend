package main

import (
	"encoding/json"
	"testing"
)

func TestSampleContentIsValidAndReproducesLabelCollisionFixture(t *testing.T) {
	var document struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
		Edges []struct {
			ID           string  `json:"id"`
			Source       string  `json:"source"`
			SourceHandle string  `json:"sourceHandle"`
			Label        string  `json:"label"`
			LabelOffset  float64 `json:"labelOffset"`
		} `json:"edges"`
	}
	if err := json.Unmarshal([]byte(sampleContent), &document); err != nil {
		t.Fatalf("sample content is not valid JSON: %v", err)
	}
	if len(document.Nodes) != 3 || len(document.Edges) != 2 {
		t.Fatalf("unexpected fixture size: nodes=%d edges=%d", len(document.Nodes), len(document.Edges))
	}
	sameSource := 0
	for _, edge := range document.Edges {
		if edge.Source == "user" && edge.SourceHandle == "right" && edge.LabelOffset == 0.3 && edge.Label != "" {
			sameSource++
		}
	}
	if sameSource != 2 {
		t.Fatalf("expected two labelled edges from the same handle, got %d", sameSource)
	}
}

func TestIDsAreStableAcrossRuns(t *testing.T) {
	ids := sampleIDs()
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			t.Fatalf("invalid or duplicate fixed id: %q", id)
		}
		seen[id] = true
	}
}

func TestSampleViewStaysOpaque(t *testing.T) {
	var view map[string]any
	if err := json.Unmarshal([]byte(sampleView), &view); err != nil {
		t.Fatalf("sample view is not valid JSON: %v", err)
	}
	for _, key := range []string{"positions", "styles", "routing"} {
		if _, ok := view[key]; !ok {
			t.Fatalf("missing legacy view key: %s", key)
		}
	}
}
