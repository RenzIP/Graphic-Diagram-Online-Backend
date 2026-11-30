package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

var (
	testAdminA = uuid.MustParse("00000000-0000-0000-0000-00000000e211")
	testAdminB = uuid.MustParse("00000000-0000-0000-0000-00000000e212")
)

type fakeAdminStore struct {
	listUsersFn       func(context.Context, adminListQuery) ([]model.UserProfile, int64, error)
	updateRoleFn      func(context.Context, uuid.UUID, uuid.UUID, string) error
	deleteUserFn      func(context.Context, uuid.UUID, uuid.UUID) error
	listWorkspacesFn  func(context.Context, adminListQuery) ([]adminWorkspaceRow, int64, error)
	deleteWorkspaceFn func(context.Context, uuid.UUID) error
	listDocumentsFn   func(context.Context, adminListQuery) ([]adminDocumentRow, int64, error)
	deleteDocumentFn  func(context.Context, uuid.UUID) error
}

func (f *fakeAdminStore) ListUsers(ctx context.Context, q adminListQuery) ([]model.UserProfile, int64, error) {
	if f.listUsersFn != nil {
		return f.listUsersFn(ctx, q)
	}
	return nil, 0, nil
}
func (f *fakeAdminStore) UpdateRole(ctx context.Context, actor, target uuid.UUID, role string) error {
	if f.updateRoleFn != nil {
		return f.updateRoleFn(ctx, actor, target, role)
	}
	return nil
}
func (f *fakeAdminStore) DeleteUser(ctx context.Context, actor, target uuid.UUID) error {
	if f.deleteUserFn != nil {
		return f.deleteUserFn(ctx, actor, target)
	}
	return nil
}
func (f *fakeAdminStore) ListWorkspaces(ctx context.Context, q adminListQuery) ([]adminWorkspaceRow, int64, error) {
	if f.listWorkspacesFn != nil {
		return f.listWorkspacesFn(ctx, q)
	}
	return nil, 0, nil
}
func (f *fakeAdminStore) DeleteWorkspace(ctx context.Context, id uuid.UUID) error {
	if f.deleteWorkspaceFn != nil {
		return f.deleteWorkspaceFn(ctx, id)
	}
	return nil
}
func (f *fakeAdminStore) ListDocuments(ctx context.Context, q adminListQuery) ([]adminDocumentRow, int64, error) {
	if f.listDocumentsFn != nil {
		return f.listDocumentsFn(ctx, q)
	}
	return nil, 0, nil
}
func (f *fakeAdminStore) DeleteDocument(ctx context.Context, id uuid.UUID) error {
	if f.deleteDocumentFn != nil {
		return f.deleteDocumentFn(ctx, id)
	}
	return nil
}

func adminHandlerApp(store adminStore, actor uuid.UUID) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("userId", actor)
		return c.Next()
	})
	h := &AdminHandler{store: store}
	app.Get("/api/admin/users", h.ListUsers)
	app.Put("/api/admin/users/:id/role", h.UpdateUserRole)
	app.Delete("/api/admin/users/:id", h.DeleteUser)
	app.Get("/api/admin/workspaces", h.ListWorkspaces)
	app.Delete("/api/admin/workspaces/:id", h.DeleteWorkspace)
	app.Get("/api/admin/documents", h.ListDocuments)
	app.Delete("/api/admin/documents/:id", h.DeleteDocument)
	return app
}

func doJSON(t *testing.T, app *fiber.App, method, path, body string) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("respons bukan objek JSON: %s", raw)
	}
	return resp.StatusCode, decoded
}

func TestGuardDecisions(t *testing.T) {
	if appErr := guardRoleChange(testAdminA, testAdminA, "admin", "user", 3); appErr != appErrSelfRoleChange() || appErr.HTTPStatus != 422 {
		t.Fatalf("demosi diri harus 422, got %v", appErr)
	}
	if appErr := guardRoleChange(testAdminA, testAdminB, "admin", "user", 1); appErr == nil || appErr.HTTPStatus != 409 {
		t.Fatalf("demosi admin terakhir harus 409, got %v", appErr)
	}
	if appErr := guardUserDeletion(testAdminA, testAdminA, "admin", 3); appErr != appErrSelfDelete() || appErr.HTTPStatus != 422 {
		t.Fatalf("hapus diri harus 422, got %v", appErr)
	}
	if appErr := guardUserDeletion(testAdminA, testAdminB, "admin", 1); appErr == nil || appErr.HTTPStatus != 409 {
		t.Fatalf("hapus admin terakhir harus 409, got %v", appErr)
	}
	if appErr := guardRoleChange(testAdminA, testAdminB, "admin", "user", 2); appErr != nil {
		t.Fatalf("demosi dengan dua admin harus diizinkan: %v", appErr)
	}
	if appErr := guardUserDeletion(testAdminA, testAdminB, "user", 3); appErr != nil {
		t.Fatalf("hapus pengguna biasa harus diizinkan: %v", appErr)
	}
}

// Pembungku ini memastikan perbandingan memakai nilai galat yang sama.
func appErrSelfRoleChange() *pkg.AppError { return errSelfRoleChange }
func appErrSelfDelete() *pkg.AppError     { return errSelfDelete }

func TestAdminEndpointsReturnStructuredGuards(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		store  adminStore
		status int
		code   string
		phrase string
	}{
		{
			name: "demosi diri", method: http.MethodPut,
			path: "/api/admin/users/" + testAdminA.String() + "/role", body: `{"role":"user"}`,
			store: &fakeAdminStore{updateRoleFn: func(context.Context, uuid.UUID, uuid.UUID, string) error {
				return errSelfRoleChange
			}},
			status: 422, code: "UNPROCESSABLE", phrase: "akun sendiri",
		},
		{
			name: "admin terakhir diturunkan", method: http.MethodPut,
			path: "/api/admin/users/" + testAdminB.String() + "/role", body: `{"role":"user"}`,
			store: &fakeAdminStore{updateRoleFn: func(context.Context, uuid.UUID, uuid.UUID, string) error {
				return errLastAdminDemote
			}},
			status: 409, code: "CONFLICT", phrase: "admin terakhir",
		},
		{
			name: "hapus diri", method: http.MethodDelete,
			path: "/api/admin/users/" + testAdminA.String(),
			store: &fakeAdminStore{deleteUserFn: func(context.Context, uuid.UUID, uuid.UUID) error {
				return errSelfDelete
			}},
			status: 422, code: "UNPROCESSABLE", phrase: "akun sendiri",
		},
		{
			name: "hapus admin terakhir", method: http.MethodDelete,
			path: "/api/admin/users/" + testAdminB.String(),
			store: &fakeAdminStore{deleteUserFn: func(context.Context, uuid.UUID, uuid.UUID) error {
				return errLastAdminDelete
			}},
			status: 409, code: "CONFLICT", phrase: "admin terakhir",
		},
		{
			name: "pemilik ruang kerja masih punya anggota", method: http.MethodDelete,
			path: "/api/admin/users/" + testAdminB.String(),
			store: &fakeAdminStore{deleteUserFn: func(context.Context, uuid.UUID, uuid.UUID) error {
				return errWorkspaceOwnerHasMembers
			}},
			status: 409, code: "CONFLICT", phrase: "anggota lain",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := doJSON(t, adminHandlerApp(tc.store, testAdminA), tc.method, tc.path, tc.body)
			if status != tc.status || body["code"] != tc.code {
				t.Fatalf("status=%d code=%v, ingin %d %s; body=%v", status, body["code"], tc.status, tc.code, body)
			}
			message, _ := body["message"].(string)
			if !strings.Contains(message, tc.phrase) {
				t.Fatalf("pesan %q tidak memuat %q", message, tc.phrase)
			}
		})
	}
}

func TestAdminPaginationValidationAndEnvelope(t *testing.T) {
	var captured adminListQuery
	store := &fakeAdminStore{listUsersFn: func(_ context.Context, q adminListQuery) ([]model.UserProfile, int64, error) {
		captured = q
		return []model.UserProfile{}, 7, nil
	}}
	app := adminHandlerApp(store, testAdminA)

	for _, path := range []string{
		"/api/admin/users?limit=101",
		"/api/admin/users?offset=-1",
		"/api/admin/users?role=superuser",
		"/api/admin/users?sort=password",
		"/api/admin/users?order=sideways",
	} {
		status, body := doJSON(t, app, http.MethodGet, path, "")
		if status != 400 || body["code"] != "BAD_REQUEST" {
			t.Fatalf("%s: status=%d body=%v", path, status, body)
		}
	}

	status, body := doJSON(t, app, http.MethodGet, "/api/admin/users?limit=2&offset=1&q=GradiOl&sort=username&order=asc", "")
	if status != 200 || body["total"] != float64(7) || body["limit"] != float64(2) || body["offset"] != float64(1) {
		t.Fatalf("envelope tidak lengkap: %v", body)
	}
	if _, ok := body["data"].([]any); !ok {
		t.Fatalf("data harus larik: %v", body["data"])
	}
	if !captured.Paginated || captured.Limit != 2 || captured.Offset != 1 || captured.Q != "GradiOl" || captured.Sort != "user_profiles.username" || captured.Order != "asc" {
		t.Fatalf("parameter server tidak sampai ke store: %+v", captured)
	}
}

func TestAdminLegacyListWithoutParamsStaysArray(t *testing.T) {
	app := adminHandlerApp(&fakeAdminStore{listUsersFn: func(context.Context, adminListQuery) ([]model.UserProfile, int64, error) {
		return []model.UserProfile{}, 9, nil
	}}, testAdminA)

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var legacy []any
	if err := json.Unmarshal(raw, &legacy); err != nil {
		t.Fatalf("bentuk lama harus tetap larik: %s", raw)
	}
	if len(legacy) != 0 {
		t.Fatalf("isi larik tidak kosong: %v", legacy)
	}
}

func TestDocumentTypeFilterValidation(t *testing.T) {
	app := adminHandlerApp(&fakeAdminStore{}, testAdminA)
	status, body := doJSON(t, app, http.MethodGet, "/api/admin/documents?type=gantt", "")
	if status != 400 || !strings.Contains(body["message"].(string), "Jenis diagram") {
		t.Fatalf("jenis diagram invalid harus ditolak: %v", body)
	}
}

func TestDeletionCoversAllSideEffects(t *testing.T) {
	creatorStatements := strings.Join(userCreatorCleanupStatements(), "\n")
	for _, table := range []string{"document_versions", "documents", "projects"} {
		if !strings.Contains(creatorStatements, "update "+table+" set created_by = null") {
			t.Fatalf("created_by pada %s tidak dibersihkan: %s", table, creatorStatements)
		}
	}

	cascadeStatements := strings.Join(workspaceCascadeStatements(), "\n")
	for _, table := range []string{"document_versions", "documents", "projects", "workspace_members", "workspaces"} {
		if !strings.Contains(cascadeStatements, "delete from "+table) {
			t.Fatalf("tabel %s tidak dihapus saat ruang kerja dihapus: %s", table, cascadeStatements)
		}
	}
	if !strings.Contains(cascadeStatements, "document_id in (select id from documents where workspace_id in ?)") {
		t.Fatalf("versi dokumen harus dihapus sebelum dokumen: %s", cascadeStatements)
	}
}

func TestRaceLastAdminCannotBothDemote(t *testing.T) {
	var mu sync.Mutex
	admins := map[uuid.UUID]bool{testAdminA: true, testAdminB: true}
	store := &fakeAdminStore{}
	store.updateRoleFn = func(_ context.Context, actor, target uuid.UUID, role string) error {
		mu.Lock()
		defer mu.Unlock()
		count := int64(0)
		for _, isAdmin := range admins {
			if isAdmin {
				count++
			}
		}
		current := "user"
		if admins[target] {
			current = "admin"
		}
		if appErr := guardRoleChange(actor, target, current, role, count); appErr != nil {
			return appErr
		}
		admins[target] = false
		return nil
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, pair := range [][2]uuid.UUID{{testAdminA, testAdminB}, {testAdminB, testAdminA}} {
		wg.Add(1)
		go func(actor, target uuid.UUID) {
			defer wg.Done()
			<-start
			results <- store.UpdateRole(context.Background(), actor, target, "user")
		}(pair[0], pair[1])
	}
	close(start)
	wg.Wait()
	close(results)

	conflicts := 0
	successes := 0
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var appErr *pkg.AppError
		if errors.As(err, &appErr) && appErr.HTTPStatus == 409 && strings.Contains(appErr.Message, "admin terakhir") {
			conflicts++
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("balapan harus menghasilkan satu sukses dan satu 409: sukses=%d konflik=%d", successes, conflicts)
	}
	remaining := 0
	for _, isAdmin := range admins {
		if isAdmin {
			remaining++
		}
	}
	if remaining != 1 {
		t.Fatalf("balapan menyisakan %d admin, ingin 1", remaining)
	}
}
