package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

type DocumentRepo struct {
	db *gorm.DB
}

func NewDocumentRepo(db *gorm.DB) *DocumentRepo {
	return &DocumentRepo{db: db}
}

func (r *DocumentRepo) FindByProject(ctx context.Context, projectID uuid.UUID, limit, offset int, diagramType, sortBy, sortOrder string) ([]model.Document, int, *pkg.AppError) {
	sortColumn := "updated_at"
	switch sortBy {
	case "created_at":
		sortColumn = "created_at"
	case "title":
		sortColumn = "title"
	}
	sortDirection := "desc"
	if sortOrder == "asc" {
		sortDirection = "asc"
	}

	query := r.db.WithContext(ctx).Model(&model.Document{}).Where("project_id = ?", projectID)
	if diagramType != "" {
		query = query.Where("diagram_type = ?", diagramType)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, pkg.ErrInternal.WithMessage("failed to list documents").WithDetails(err.Error())
	}

	var docs []model.Document
	err := query.
		Order(sortColumn + " " + sortDirection).
		Limit(limit).
		Offset(offset).
		Find(&docs).Error
	if err != nil {
		return nil, 0, pkg.ErrInternal.WithMessage("failed to list documents").WithDetails(err.Error())
	}

	return docs, int(total), nil
}

func (r *DocumentRepo) FindByID(ctx context.Context, id uuid.UUID) (*model.Document, *pkg.AppError) {
	doc := new(model.Document)
	err := r.db.WithContext(ctx).First(doc, "id = ?", id).Error
	if appErr := handleGormError(err, "document"); appErr != nil {
		return nil, appErr
	}
	return doc, nil
}

func (r *DocumentRepo) Insert(ctx context.Context, doc *model.Document) *pkg.AppError {
	if err := r.db.WithContext(ctx).Create(doc).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to create document").WithDetails(err.Error())
	}
	return nil
}

func (r *DocumentRepo) Update(ctx context.Context, doc *model.Document) *pkg.AppError {
	if err := r.db.WithContext(ctx).Save(doc).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to update document").WithDetails(err.Error())
	}
	return nil
}

// UpdateIfVersion applies a write only while the stored revision still equals
// the one the caller saw. The check and the write are a single SQL statement,
// which closes the race window between FindByID and Save. It returns false on
// a lost race so the service can answer 409 without overwriting a peer.
func (r *DocumentRepo) UpdateIfVersion(ctx context.Context, doc *model.Document, expectedVersion int) (bool, *pkg.AppError) {
	result := r.db.WithContext(ctx).
		Model(&model.Document{}).
		Where("id = ? AND version = ?", doc.ID, expectedVersion).
		Updates(map[string]any{
			"title":        doc.Title,
			"project_id":   doc.ProjectID,
			"diagram_type": doc.DiagramType,
			"content":      doc.Content,
			"view":         doc.View,
			"version":      doc.Version,
			"updated_at":   doc.UpdatedAt,
		})
	if result.Error != nil {
		return false, pkg.ErrInternal.WithMessage("failed to update document").WithDetails(result.Error.Error())
	}
	return result.RowsAffected > 0, nil
}

func (r *DocumentRepo) Delete(ctx context.Context, id uuid.UUID) *pkg.AppError {
	// Delete all historical versions first to avoid orphaned data (Cascade Delete)
	if err := r.db.WithContext(ctx).Delete(&model.DocumentVersion{}, "document_id = ?", id).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to delete document versions").WithDetails(err.Error())
	}

	if err := r.db.WithContext(ctx).Delete(&model.Document{}, "id = ?", id).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to delete document").WithDetails(err.Error())
	}
	return nil
}

func (r *DocumentRepo) FindRecent(ctx context.Context, userID uuid.UUID, limit int) ([]RecentDocumentRow, *pkg.AppError) {
	var recent []RecentDocumentRow
	err := r.db.WithContext(ctx).Raw(`
		select d.id, d.title, d.diagram_type, d.workspace_id, w.name as workspace_name,
			d.project_id, p.name as project_name, d.updated_at
		from documents d
		join workspace_members wm on wm.workspace_id = d.workspace_id
		join workspaces w on w.id = d.workspace_id
		left join projects p on p.id = d.project_id
		where wm.user_id = ?
		order by d.updated_at desc
		limit ?
	`, userID, limit).Scan(&recent).Error
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to fetch recent documents").WithDetails(err.Error())
	}
	return recent, nil
}

type RecentDocumentRow struct {
	ID            uuid.UUID  `json:"id"`
	Title         string     `json:"title"`
	DiagramType   string     `json:"diagram_type"`
	WorkspaceID   uuid.UUID  `json:"workspace_id"`
	WorkspaceName string     `json:"workspace_name"`
	ProjectID     *uuid.UUID `json:"project_id"`
	ProjectName   *string    `json:"project_name"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (r *DocumentRepo) CreateVersion(ctx context.Context, version *model.DocumentVersion) *pkg.AppError {
	if err := r.db.WithContext(ctx).Create(version).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to create document version").WithDetails(err.Error())
	}
	return nil
}

func (r *DocumentRepo) ListVersions(ctx context.Context, documentID uuid.UUID) ([]model.DocumentVersion, *pkg.AppError) {
	var versions []model.DocumentVersion
	err := r.db.WithContext(ctx).
		Where("document_id = ?", documentID).
		Order("version desc").
		Find(&versions).Error
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to fetch document versions").WithDetails(err.Error())
	}
	return versions, nil
}

func (r *DocumentRepo) GetVersion(ctx context.Context, documentID uuid.UUID, version int) (*model.DocumentVersion, *pkg.AppError) {
	docVer := new(model.DocumentVersion)
	err := r.db.WithContext(ctx).First(docVer, "document_id = ? AND version = ?", documentID, version).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, pkg.ErrNotFound.WithMessage("document version not found")
		}
		return nil, pkg.ErrInternal.WithMessage("failed to fetch document version").WithDetails(err.Error())
	}
	return docVer, nil
}

func (r *DocumentRepo) GetLatestVersion(ctx context.Context, documentID uuid.UUID) (*model.DocumentVersion, *pkg.AppError) {
	docVer := new(model.DocumentVersion)
	err := r.db.WithContext(ctx).
		Where("document_id = ?", documentID).
		Order("version desc").
		First(docVer).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Not found is acceptable, means no version exists yet
		}
		return nil, pkg.ErrInternal.WithMessage("failed to fetch latest document version").WithDetails(err.Error())
	}
	return docVer, nil
}
