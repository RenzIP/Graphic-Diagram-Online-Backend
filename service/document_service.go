package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/dto"
	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
	"github.com/RenzIP/Graphic-Diagram-Online/repository"
)

// DocumentService handles document business logic with authorization.
type DocumentService struct {
	docRepo  *repository.DocumentRepo
	projRepo *repository.ProjectRepo
	wsSvc    *WorkspaceService
}

// NewDocumentService creates a new DocumentService.
func NewDocumentService(docRepo *repository.DocumentRepo, projRepo *repository.ProjectRepo, wsSvc *WorkspaceService) *DocumentService {
	return &DocumentService{docRepo: docRepo, projRepo: projRepo, wsSvc: wsSvc}
}

// ListByProject returns paginated documents for a project. Requires workspace membership.
func (s *DocumentService) ListByProject(ctx context.Context, userID, projectID uuid.UUID, pq dto.PaginationQuery, diagramType, sortBy, sortOrder string) (*dto.DocumentListResp, *pkg.AppError) {
	// We need the project to know its workspace for auth
	proj, appErr := s.findProjectForAuth(ctx, projectID, userID)
	if appErr != nil {
		return nil, appErr
	}
	_ = proj // used only for auth check above

	docs, total, appErr := s.docRepo.FindByProject(ctx, projectID, pq.PerPage, pq.Offset(), diagramType, sortBy, sortOrder)
	if appErr != nil {
		return nil, appErr
	}

	items := make([]dto.DocumentListItem, 0, len(docs))
	for _, d := range docs {
		items = append(items, toDocumentListItem(&d))
	}

	meta := dto.NewPaginationMeta(pq, total)
	return &dto.DocumentListResp{Data: items, Meta: meta}, nil
}

// AuthorizeDocumentAccess checks that the user is a member of the document's
// workspace and returns their role. Used by the WebSocket handler to gate
// realtime access, mirroring the membership checks on the REST paths.
// Returns a plain error (not *pkg.AppError) so callers assigning to an
// error interface don't hit the typed-nil trap on the success path.
func (s *DocumentService) AuthorizeDocumentAccess(ctx context.Context, userID, docID uuid.UUID) (string, error) {
	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return "", appErr
	}
	role, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID)
	if appErr != nil {
		return "", appErr
	}
	return role, nil
}

// ResolveFirstName returns the user's first name (first word of their display
// name), used by the WebSocket layer to label collaborators when the JWT lacks
// a username claim. Returns "" if the user or name can't be resolved.
func (s *DocumentService) ResolveFirstName(ctx context.Context, userID uuid.UUID) string {
	user, appErr := s.wsSvc.userRepo.FindByID(ctx, userID)
	if appErr != nil || user == nil {
		return ""
	}
	var full string
	if user.Name != nil && *user.Name != "" {
		full = *user.Name
	} else if user.FullName != nil {
		full = *user.FullName
	}
	fields := strings.Fields(strings.TrimSpace(full))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// GetByID returns a single document with full content. Requires workspace membership.
func (s *DocumentService) GetByID(ctx context.Context, userID, docID uuid.UUID) (*dto.DocumentResp, *pkg.AppError) {
	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return nil, appErr
	}

	// Check workspace membership
	if _, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID); appErr != nil {
		return nil, appErr
	}

	return toDocumentResp(doc), nil
}

// Create creates a new document. Requires editor or owner role.
func (s *DocumentService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateDocumentReq) (*dto.DocumentResp, *pkg.AppError) {
	if appErr := pkg.Validate(req); appErr != nil {
		return nil, appErr
	}

	workspaceID, err := uuid.Parse(req.WorkspaceID)
	if err != nil {
		return nil, pkg.ErrBadRequest.WithMessage("invalid workspace_id")
	}

	role, appErr := s.wsSvc.RequireMembership(ctx, workspaceID, userID)
	if appErr != nil {
		return nil, appErr
	}
	if role == "viewer" {
		return nil, pkg.ErrForbidden.WithMessage("viewers cannot create documents")
	}

	// Parse optional project_id and ensure it belongs to the same workspace.
	var projectID *uuid.UUID
	if req.ProjectID != nil && *req.ProjectID != "" {
		pid, err := uuid.Parse(*req.ProjectID)
		if err != nil {
			return nil, pkg.ErrBadRequest.WithMessage("invalid project_id")
		}
		proj, appErr := s.projRepo.FindByID(ctx, pid)
		if appErr != nil {
			return nil, appErr
		}
		if appErr := ensureProjectInWorkspace(proj, workspaceID); appErr != nil {
			return nil, appErr
		}
		projectID = &pid
	}

	title := req.Title
	if title == "" {
		title = "Untitled"
	}

	// Default content/view
	content := json.RawMessage(`{"nodes":[],"edges":[]}`)
	if req.Content != nil {
		content = *req.Content
	}
	view := json.RawMessage(`{"positions":{},"styles":{},"routing":{}}`)
	if req.View != nil {
		view = *req.View
	}

	doc := &model.Document{
		ID:          uuid.New(),
		ProjectID:   projectID,
		WorkspaceID: workspaceID,
		Title:       title,
		DiagramType: req.DiagramType,
		Content:     model.JSONB(content),
		View:        model.JSONB(view),
		Version:     1,
		CreatedBy:   &userID,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if appErr := s.docRepo.Insert(ctx, doc); appErr != nil {
		return nil, appErr
	}

	return toDocumentResp(doc), nil
}

// Update modifies a document. Requires editor or owner role.
// Every actual change advances the version column, which doubles as the
// ETag used by If-Match. Omitting If-Match keeps legacy last-write-wins.
func (s *DocumentService) Update(ctx context.Context, userID, docID uuid.UUID, req dto.UpdateDocumentReq) (*dto.DocumentResp, *pkg.AppError) {
	// Keep content/view opaque: reject only obviously unsafe payloads before any
	// write happens. Unknown nested fields are preserved byte-for-byte below.
	if appErr := validateDocumentSection("content", req.Content); appErr != nil {
		return nil, appErr
	}
	if appErr := validateDocumentSection("view", req.View); appErr != nil {
		return nil, appErr
	}
	// B4: diagram_type is optional on PUT. A supplied value must fit the enum
	// already enforced on create and by the database CHECK constraint; nil
	// keeps the stored type, so old clients are unaffected.
	if appErr := validateDiagramTypeUpdate(req.DiagramType); appErr != nil {
		return nil, appErr
	}

	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return nil, appErr
	}

	role, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID)
	if appErr != nil {
		return nil, appErr
	}
	if role == "viewer" {
		return nil, pkg.ErrForbidden.WithMessage("viewers cannot update documents")
	}

	// Check before touching any field so a rejected write cannot leave a
	// half-applied in-memory document behind.
	expectedVersion := doc.Version
	if appErr := validateIfMatch(req.IfMatch, expectedVersion); appErr != nil {
		return nil, appErr
	}

	// Validate a requested project change before mutating any field so a
	// cross-workspace project_id is rejected without a partial write.
	var requestedProjectID *uuid.UUID
	if req.ProjectID != nil && *req.ProjectID != "" {
		pid, err := uuid.Parse(*req.ProjectID)
		if err != nil {
			return nil, pkg.ErrBadRequest.WithMessage("invalid project_id")
		}
		proj, appErr := s.projRepo.FindByID(ctx, pid)
		if appErr != nil {
			return nil, appErr
		}
		if appErr := ensureProjectInWorkspace(proj, doc.WorkspaceID); appErr != nil {
			return nil, appErr
		}
		requestedProjectID = &pid
	}

	// Capture the pre-write state. The history snapshot is only created after
	// the conditional write wins, so a losing writer never pollutes history.
	oldContent, oldView := doc.Content, doc.View
	changed := false
	contentChanged := false

	if req.Title != nil && *req.Title != doc.Title {
		doc.Title = *req.Title
		changed = true
	}
	if req.ProjectID != nil {
		next := requestedProjectID // nil means clear/orphan the document
		if !uuidPtrEqual(next, doc.ProjectID) {
			doc.ProjectID = next
			changed = true
		}
	}
	// Like title/project, a diagram_type change advances the revision but does
	// not create a history snapshot: document_versions has no type column.
	if req.DiagramType != nil && *req.DiagramType != doc.DiagramType {
		doc.DiagramType = *req.DiagramType
		changed = true
	}
	if req.Content != nil && string(*req.Content) != string(doc.Content) {
		doc.Content = model.JSONB(*req.Content)
		changed = true
		contentChanged = true
	}
	if req.View != nil && string(*req.View) != string(doc.View) {
		doc.View = model.JSONB(*req.View)
		changed = true
		contentChanged = true
	}

	shouldSnapshot := false
	if contentChanged {
		// Existing 2-minute throttle keeps the old snapshot behavior intact;
		// version now advances on every change so If-Match stays meaningful.
		latestVer, appErr := s.docRepo.GetLatestVersion(ctx, doc.ID)
		if appErr != nil {
			return nil, appErr
		}
		shouldSnapshot = latestVer == nil || time.Since(latestVer.CreatedAt) > 2*time.Minute
	}

	if changed {
		doc.Version++
	}
	doc.UpdatedAt = time.Now()

	updated, appErr := s.docRepo.UpdateIfVersion(ctx, doc, expectedVersion)
	if appErr != nil {
		return nil, appErr
	}
	if !updated {
		currentVersion := expectedVersion
		if fresh, lookupErr := s.docRepo.FindByID(ctx, docID); lookupErr == nil && fresh != nil {
			currentVersion = fresh.Version
		}
		return nil, versionConflictError(expectedVersion, currentVersion)
	}

	if shouldSnapshot {
		snapshot := &model.DocumentVersion{
			ID:         uuid.New(),
			DocumentID: doc.ID,
			Version:    expectedVersion,
			Content:    oldContent,
			View:       oldView,
			CreatedBy:  &userID,
			CreatedAt:  time.Now(),
		}
		if err := s.docRepo.CreateVersion(ctx, snapshot); err != nil {
			return nil, err
		}
	}

	return toDocumentResp(doc), nil
}

// ListVersions returns all historical versions of a document.
// Limits to most recent 50 versions to prevent unbounded growth.
func (s *DocumentService) ListVersions(ctx context.Context, userID, docID uuid.UUID) (*dto.DocumentVersionListResp, *pkg.AppError) {
	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return nil, appErr
	}

	if _, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID); appErr != nil {
		return nil, appErr
	}

	versions, appErr := s.docRepo.ListVersions(ctx, docID)
	if appErr != nil {
		return nil, appErr
	}

	// Limit to most recent 50 versions
	if len(versions) > 50 {
		versions = versions[:50]
	}

	items := make([]dto.DocumentVersionResp, 0, len(versions))
	for _, v := range versions {
		var createdBy *string
		if v.CreatedBy != nil {
			s := v.CreatedBy.String()
			createdBy = &s
		}
		items = append(items, dto.DocumentVersionResp{
			ID:        v.ID.String(),
			Version:   v.Version,
			Content:   json.RawMessage(v.Content),
			View:      json.RawMessage(v.View),
			CreatedBy: createdBy,
			CreatedAt: v.CreatedAt,
		})
	}

	return &dto.DocumentVersionListResp{Data: items}, nil
}

// RestoreVersion restores a document to a specific historical version.
func (s *DocumentService) RestoreVersion(ctx context.Context, userID, docID uuid.UUID, version int) (*dto.DocumentResp, *pkg.AppError) {
	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return nil, appErr
	}

	role, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID)
	if appErr != nil {
		return nil, appErr
	}
	if role == "viewer" {
		return nil, pkg.ErrForbidden.WithMessage("viewers cannot restore documents")
	}

	ver, appErr := s.docRepo.GetVersion(ctx, docID, version)
	if appErr != nil {
		return nil, appErr
	}

	// Save current state before restoring
	currentVersion := &model.DocumentVersion{
		ID:         uuid.New(),
		DocumentID: doc.ID,
		Version:    doc.Version,
		Content:    doc.Content,
		View:       doc.View,
		CreatedBy:  &userID,
		CreatedAt:  time.Now(),
	}
	if err := s.docRepo.CreateVersion(ctx, currentVersion); err != nil {
		return nil, err
	}

	doc.Content = ver.Content
	doc.View = ver.View
	doc.Version++
	doc.UpdatedAt = time.Now()

	if appErr := s.docRepo.Update(ctx, doc); appErr != nil {
		return nil, appErr
	}

	return toDocumentResp(doc), nil
}

// Delete removes a document. Owner role only.
func (s *DocumentService) Delete(ctx context.Context, userID, docID uuid.UUID) *pkg.AppError {
	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return appErr
	}

	role, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID)
	if appErr != nil {
		return appErr
	}
	if role != "owner" {
		return pkg.ErrForbidden.WithMessage("only workspace owners can delete documents")
	}

	return s.docRepo.Delete(ctx, docID)
}

// ListRecent returns the N most recently updated documents across all user's workspaces.
func (s *DocumentService) ListRecent(ctx context.Context, userID uuid.UUID, limit int) (*dto.RecentDocumentResp, *pkg.AppError) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	rows, appErr := s.docRepo.FindRecent(ctx, userID, limit)
	if appErr != nil {
		return nil, appErr
	}

	items := make([]dto.RecentDocumentItem, 0, len(rows))
	for _, row := range rows {
		var projectID *string
		if row.ProjectID != nil {
			pid := row.ProjectID.String()
			projectID = &pid
		}
		items = append(items, dto.RecentDocumentItem{
			ID:            row.ID.String(),
			Title:         row.Title,
			DiagramType:   row.DiagramType,
			WorkspaceID:   row.WorkspaceID.String(),
			WorkspaceName: row.WorkspaceName,
			ProjectID:     projectID,
			ProjectName:   row.ProjectName,
			UpdatedAt:     row.UpdatedAt,
		})
	}

	return &dto.RecentDocumentResp{Data: items}, nil
}

// findProjectForAuth finds a project and checks user membership in its workspace.
func (s *DocumentService) findProjectForAuth(ctx context.Context, projectID, userID uuid.UUID) (*model.Project, *pkg.AppError) {
	proj, appErr := s.projRepo.FindByID(ctx, projectID)
	if appErr != nil {
		return nil, appErr
	}
	// Verify user is a member of the project's workspace
	if _, appErr := s.wsSvc.RequireMembership(ctx, proj.WorkspaceID, userID); appErr != nil {
		return nil, appErr
	}
	return proj, nil
}

// ensureProjectInWorkspace rejects projects that do not exist or belong to a
// different workspace than the document.
func ensureProjectInWorkspace(project *model.Project, workspaceID uuid.UUID) *pkg.AppError {
	if project == nil {
		return pkg.ErrNotFound.WithMessage("project not found")
	}
	if project.WorkspaceID != workspaceID {
		return pkg.ErrForbidden.WithMessage("project does not belong to this workspace")
	}
	return nil
}

func toDocumentResp(d *model.Document) *dto.DocumentResp {
	var projectID *string
	if d.ProjectID != nil {
		s := d.ProjectID.String()
		projectID = &s
	}
	var createdBy *string
	if d.CreatedBy != nil {
		s := d.CreatedBy.String()
		createdBy = &s
	}
	return &dto.DocumentResp{
		ID:          d.ID.String(),
		ProjectID:   projectID,
		WorkspaceID: d.WorkspaceID.String(),
		Title:       d.Title,
		DiagramType: d.DiagramType,
		Content:     json.RawMessage(d.Content),
		View:        json.RawMessage(d.View),
		Version:     d.Version,
		CreatedBy:   createdBy,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func toDocumentListItem(d *model.Document) dto.DocumentListItem {
	var projectID *string
	if d.ProjectID != nil {
		s := d.ProjectID.String()
		projectID = &s
	}
	var createdBy *string
	if d.CreatedBy != nil {
		s := d.CreatedBy.String()
		createdBy = &s
	}
	return dto.DocumentListItem{
		ID:          d.ID.String(),
		ProjectID:   projectID,
		WorkspaceID: d.WorkspaceID.String(),
		Title:       d.Title,
		DiagramType: d.DiagramType,
		Version:     d.Version,
		CreatedBy:   createdBy,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}
