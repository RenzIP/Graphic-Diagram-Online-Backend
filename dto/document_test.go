package dto

import (
	"encoding/json"
	"testing"
)

func TestUpdateDocumentReqKeepsContentAndViewOpaque(t *testing.T) {
	body := []byte(`{
		"content":{"nodes":[],"edges":[],"x_future":{"a":1}},
		"view":{"positions":{},"x_view_future":[1,2]},
		"title":"Flowmap user"
	}`)
	var req UpdateDocumentReq
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if req.Content == nil || req.View == nil {
		t.Fatal("content/view must be decoded")
	}
	if !json.Valid(*req.Content) || !json.Valid(*req.View) {
		t.Fatal("content/view must remain valid JSON")
	}
	if string(*req.Content) != `{"nodes":[],"edges":[],"x_future":{"a":1}}` {
		t.Fatalf("content changed: %s", *req.Content)
	}
	if string(*req.View) != `{"positions":{},"x_view_future":[1,2]}` {
		t.Fatalf("view changed: %s", *req.View)
	}
	if req.Title == nil || *req.Title != "Flowmap user" {
		t.Fatal("title must decode normally")
	}
}

func TestUpdateDocumentReqOmittedFieldsStayNil(t *testing.T) {
	var req UpdateDocumentReq
	if err := json.Unmarshal([]byte(`{"title":"only title"}`), &req); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if req.Content != nil || req.View != nil || req.ProjectID != nil {
		t.Fatal("omitted fields must remain nil so the old value is kept")
	}
	if err := json.Unmarshal([]byte(`{"content":null,"view":null}`), &req); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if req.Content != nil || req.View != nil {
		t.Fatal("JSON null must behave like an omitted field")
	}
}
