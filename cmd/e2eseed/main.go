// Command e2eseed creates an idempotent test-only account and sample diagram.
// It never touches a real user account and does not alter existing rows.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"golang.org/x/crypto/bcrypt"

	"github.com/RenzIP/Graphic-Diagram-Online/config"
	"github.com/RenzIP/Graphic-Diagram-Online/db"
)

const (
	testUserID      = "00000000-0000-0000-0000-00000000e201"
	testWorkspaceID = "00000000-0000-0000-0000-00000000e202"
	testProjectID   = "00000000-0000-0000-0000-00000000e203"
	testDocumentID  = "00000000-0000-0000-0000-00000000e204"
)

// sampleContent mirrors a small Flowmap-style diagram: two labelled edges
// leave the same source node from the same handle, which reproduces the
// label-collision regression reported during manual testing.
const sampleContent = `{
  "nodes": [
    {"id":"user","type":"process","position":{"x":260,"y":300},"label":"Pengguna","width":120,"height":60},
    {"id":"email","type":"process","position":{"x":580,"y":180},"label":"Kirim Email","width":150,"height":60},
    {"id":"google","type":"process","position":{"x":580,"y":380},"label":"Google atau GitHub","width":170,"height":60}
  ],
  "edges": [
    {"id":"e-email","source":"user","target":"email","sourceHandle":"right","targetHandle":"left","label":"Email","labelOffset":0.3,"type":"default","markerEnd":"arrow"},
    {"id":"e-google","source":"user","target":"google","sourceHandle":"right","targetHandle":"left","label":"Google atau GitHub","labelOffset":0.3,"type":"default","markerEnd":"arrow"}
  ]
}`

const sampleView = `{"positions":{},"styles":{},"routing":{}}`

func sampleIDs() []string {
	return []string{testUserID, testWorkspaceID, testProjectID, testDocumentID}
}

func main() {
	password := os.Getenv("E2E_SEED_PASSWORD")
	if password == "" {
		log.Fatal("E2E_SEED_PASSWORD is required for the local test account")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("hash test password: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	database, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer db.Disconnect(database)

	ctx := context.Background()
	statements := []struct {
		name string
		sql  string
		args []any
	}{
		{"test user", `insert into user_profiles
			(id, username, password, role, email, full_name, created_at)
			values (?, 'gradiol_e2e', ?, 'user', 'gradiol-e2e@example.invalid', 'GradiOl E2E', now())
			on conflict (id) do nothing`, []any{testUserID, string(hash)}},
		{"test workspace", `insert into workspaces
			(id, name, slug, owner_id, created_at, updated_at)
			values (?, 'E2E Workspace', 'gradiol-e2e-workspace', ?, now(), now())
			on conflict (id) do nothing`, []any{testWorkspaceID, testUserID}},
		{"test membership", `insert into workspace_members
			(workspace_id, user_id, role, joined_at)
			values (?, ?, 'owner', now())
			on conflict (workspace_id, user_id) do nothing`, []any{testWorkspaceID, testUserID}},
		{"test project", `insert into projects
			(id, workspace_id, name, created_by, created_at, updated_at)
			values (?, ?, 'E2E Project', ?, now(), now())
			on conflict (id) do nothing`, []any{testProjectID, testWorkspaceID, testUserID}},
		{"sample diagram", `insert into documents
			(id, project_id, workspace_id, title, diagram_type, content, view, version, created_by, created_at, updated_at)
			values (?, ?, ?, 'Flowmap user (e2e)', 'flowchart', ?::jsonb, ?::jsonb, 1, ?, now(), now())
			on conflict (id) do nothing`, []any{testDocumentID, testProjectID, testWorkspaceID, sampleContent, sampleView, testUserID}},
	}
	for _, statement := range statements {
		if err := database.WithContext(ctx).Exec(statement.sql, statement.args...).Error; err != nil {
			log.Fatalf("seed %s: %v", statement.name, err)
		}
	}

	fmt.Printf("Seeded test account gradiol_e2e with document %s\n", testDocumentID)
	fmt.Println("Re-running this command is safe: existing rows are never changed.")
}
