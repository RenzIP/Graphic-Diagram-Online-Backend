package dto

import (
	"encoding/json"
	"testing"
)

func TestUpdateDocumentReqDiagramTypeIsOptional(t *testing.T) {
	var req UpdateDocumentReq
	if err := json.Unmarshal([]byte(`{"title":"only title"}`), &req); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if req.DiagramType != nil {
		t.Fatal("an omitted diagram_type must stay nil so the stored value is kept")
	}

	if err := json.Unmarshal([]byte(`{"diagram_type":null}`), &req); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if req.DiagramType != nil {
		t.Fatal("JSON null must behave like an omitted diagram_type")
	}

	if err := json.Unmarshal([]byte(`{"diagram_type":"erd","title":"Flowmap user"}`), &req); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if req.DiagramType == nil || *req.DiagramType != "erd" {
		t.Fatal("a supplied diagram_type must decode as a non-nil pointer")
	}
	if req.Title == nil || *req.Title != "Flowmap user" {
		t.Fatal("legacy fields must still decode alongside diagram_type")
	}
}

func TestDocumentRespStillExposesDiagramType(t *testing.T) {
	body := []byte(`{"id":"doc-1","diagram_type":"mindmap","version":7}`)
	var resp DocumentResp
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if resp.DiagramType != "mindmap" {
		t.Fatalf("diagram_type disappeared from the response: %q", resp.DiagramType)
	}
}
