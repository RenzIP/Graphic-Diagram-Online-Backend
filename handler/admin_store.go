package handler

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

type adminWorkspaceRow struct {
	model.Workspace
	OwnerName  string `json:"owner_name"`
	OwnerEmail string `json:"owner_email"`
}

type adminDocumentRow struct {
	model.Document
	WorkspaceName string `json:"workspace_name"`
	ProjectName   string `json:"project_name"`
	CreatorName   string `json:"creator_name"`
}

// adminStore memisahkan akses data admin agar pengaman dapat diuji tanpa DB.
type adminStore interface {
	ListUsers(ctx context.Context, q adminListQuery) ([]model.UserProfile, int64, error)
	UpdateRole(ctx context.Context, actorID, targetID uuid.UUID, role string) error
	DeleteUser(ctx context.Context, actorID, targetID uuid.UUID) error
	ListWorkspaces(ctx context.Context, q adminListQuery) ([]adminWorkspaceRow, int64, error)
	DeleteWorkspace(ctx context.Context, workspaceID uuid.UUID) error
	ListDocuments(ctx context.Context, q adminListQuery) ([]adminDocumentRow, int64, error)
	DeleteDocument(ctx context.Context, documentID uuid.UUID) error
}

type gormAdminStore struct {
	db *gorm.DB
}

func newGormAdminStore(db *gorm.DB) adminStore {
	return &gormAdminStore{db: db}
}

func storeError(err error, fallback string) *pkg.AppError {
	var appErr *pkg.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	// Rincian database sengaja tidak dikirim ke klien.
	return pkg.ErrInternal.WithMessage(fallback)
}

func lockedAdminIDs(tx *gorm.DB) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	// FOR UPDATE mengunci semua baris admin sehingga dua transaksi yang
	// menurunkan/menghapus admin tidak boleh melihat jumlah admin yang basi.
	if err := tx.Raw(`select id from user_profiles where role = 'admin' for update`).Scan(&ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func requireActiveAdmin(tx *gorm.DB, actorID uuid.UUID) error {
	var actor model.UserProfile
	if err := tx.First(&actor, "id = ?", actorID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errAdminAccessChanged
		}
		return err
	}
	if !strings.EqualFold(actor.Role, "admin") || !strings.EqualFold(actor.Status, "active") {
		return errAdminAccessChanged
	}
	return nil
}

func userCreatorCleanupStatements() []string {
	return []string{
		`update document_versions set created_by = null where created_by = ?`,
		`update documents set created_by = null where created_by = ?`,
		`update projects set created_by = null where created_by = ?`,
	}
}

func workspaceCascadeStatements() []string {
	return []string{
		`delete from document_versions where document_id in (select id from documents where workspace_id in ?)`,
		`delete from documents where workspace_id in ?`,
		`delete from projects where workspace_id in ?`,
		`delete from workspace_members where workspace_id in ?`,
		`delete from workspaces where id in ?`,
	}
}

func userFilter(db *gorm.DB, q adminListQuery) *gorm.DB {
	db = db.Model(&model.UserProfile{})
	if q.Role != "" {
		db = db.Where("user_profiles.role = ?", q.Role)
	}
	if q.Q != "" {
		pattern := escapeLike(q.Q)
		db = db.Where(`(user_profiles.username ILIKE ? ESCAPE '\' OR user_profiles.email ILIKE ? ESCAPE '\' OR COALESCE(user_profiles.full_name, '') ILIKE ? ESCAPE '\' OR COALESCE(user_profiles.name, '') ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern)
	}
	return db
}

func (s *gormAdminStore) ListUsers(ctx context.Context, q adminListQuery) ([]model.UserProfile, int64, error) {
	var total int64
	if err := userFilter(s.db.WithContext(ctx), q).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := userFilter(s.db.WithContext(ctx), q).Order(q.orderClause())
	if q.Paginated {
		rows = rows.Limit(q.Limit).Offset(q.Offset)
	}
	var users []model.UserProfile
	if err := rows.Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (s *gormAdminStore) UpdateRole(ctx context.Context, actorID, targetID uuid.UUID, role string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		adminIDs, err := lockedAdminIDs(tx)
		if err != nil {
			return err
		}
		if err := requireActiveAdmin(tx, actorID); err != nil {
			return err
		}
		var target model.UserProfile
		if err := tx.First(&target, "id = ?", targetID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errAdminTargetNotFound
			}
			return err
		}
		next := strings.ToLower(strings.TrimSpace(role))
		if appErr := guardRoleChange(actorID, targetID, target.Role, next, int64(len(adminIDs))); appErr != nil {
			return guardDetail(appErr, "target_id", targetID)
		}
		now := time.Now()
		result := tx.Model(&model.UserProfile{}).Where("id = ?", targetID).Updates(map[string]any{
			"role":          next,
			"token_version": gorm.Expr("token_version + 1"),
			"updated_at":    now,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errAdminTargetNotFound
		}
		// Revoke all refresh tokens so the target's existing sessions cannot renew.
		if err := tx.Model(&model.RefreshToken{}).
			Where("user_id = ? AND revoked_at IS NULL", targetID).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
		return nil
	})
}

func (s *gormAdminStore) DeleteUser(ctx context.Context, actorID, targetID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		adminIDs, err := lockedAdminIDs(tx)
		if err != nil {
			return err
		}
		if err := requireActiveAdmin(tx, actorID); err != nil {
			return err
		}
		var target model.UserProfile
		if err := tx.First(&target, "id = ?", targetID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errAdminTargetNotFound
			}
			return err
		}
		if appErr := guardUserDeletion(actorID, targetID, target.Role, int64(len(adminIDs))); appErr != nil {
			return guardDetail(appErr, "target_id", targetID)
		}

		var ownedWorkspaces []uuid.UUID
		if err := tx.Raw(`select id from workspaces where owner_id = ?`, targetID).Scan(&ownedWorkspaces).Error; err != nil {
			return err
		}
		if len(ownedWorkspaces) > 0 {
			var otherMembers int64
			if err := tx.Model(&model.WorkspaceMember{}).
				Where("workspace_id in ? and user_id <> ?", ownedWorkspaces, targetID).
				Count(&otherMembers).Error; err != nil {
				return err
			}
			if otherMembers > 0 {
				return guardDetail(errWorkspaceOwnerHasMembers, "target_id", targetID)
			}
		}

		// Kolom created_by nullable: NULL lebih jujur daripada ID pengguna
		// yang sudah dihapus. Dilakukan untuk semua tabel yang memakainya.
		for _, statement := range userCreatorCleanupStatements() {
			if err := tx.Exec(statement, targetID).Error; err != nil {
				return err
			}
		}
		if len(ownedWorkspaces) > 0 {
			for _, statement := range workspaceCascadeStatements() {
				if err := tx.Exec(statement, ownedWorkspaces).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Exec(`delete from workspace_members where user_id = ?`, targetID).Error; err != nil {
			return err
		}
		result := tx.Delete(&model.UserProfile{}, "id = ?", targetID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errAdminTargetNotFound
		}
		return nil
	})
}

func workspaceFilter(db *gorm.DB, q adminListQuery) *gorm.DB {
	db = db.Table("workspaces").
		Joins("left join user_profiles on user_profiles.id = workspaces.owner_id")
	if q.Q != "" {
		pattern := escapeLike(q.Q)
		db = db.Where(`(workspaces.name ILIKE ? ESCAPE '\' OR workspaces.slug ILIKE ? ESCAPE '\' OR COALESCE(user_profiles.username, '') ILIKE ? ESCAPE '\' OR COALESCE(user_profiles.email, '') ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern)
	}
	return db
}

func (s *gormAdminStore) ListWorkspaces(ctx context.Context, q adminListQuery) ([]adminWorkspaceRow, int64, error) {
	var total int64
	if err := workspaceFilter(s.db.WithContext(ctx), q).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := workspaceFilter(s.db.WithContext(ctx), q).
		Select("workspaces.*, user_profiles.username as owner_name, user_profiles.email as owner_email").
		Order(q.orderClause())
	if q.Paginated {
		rows = rows.Limit(q.Limit).Offset(q.Offset)
	}
	var results []adminWorkspaceRow
	if err := rows.Scan(&results).Error; err != nil {
		return nil, 0, err
	}
	return results, total, nil
}

func (s *gormAdminStore) DeleteWorkspace(ctx context.Context, workspaceID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.Workspace{}).Where("id = ?", workspaceID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errWorkspaceNotFound
		}
		for _, statement := range []string{
			`delete from document_versions where document_id in (select id from documents where workspace_id = ?)`,
			`delete from documents where workspace_id = ?`,
			`delete from projects where workspace_id = ?`,
			`delete from workspace_members where workspace_id = ?`,
		} {
			if err := tx.Exec(statement, workspaceID).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&model.Workspace{}, "id = ?", workspaceID).Error
	})
}

func documentFilter(db *gorm.DB, q adminListQuery) *gorm.DB {
	db = db.Table("documents").
		Joins("left join workspaces on workspaces.id = documents.workspace_id").
		Joins("left join projects on projects.id = documents.project_id").
		Joins("left join user_profiles on user_profiles.id = documents.created_by")
	if q.DocType != "" {
		db = db.Where("documents.diagram_type = ?", q.DocType)
	}
	if q.Q != "" {
		pattern := escapeLike(q.Q)
		db = db.Where(`(documents.title ILIKE ? ESCAPE '\' OR COALESCE(workspaces.name, '') ILIKE ? ESCAPE '\' OR COALESCE(projects.name, '') ILIKE ? ESCAPE '\' OR COALESCE(user_profiles.username, '') ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern)
	}
	return db
}

func (s *gormAdminStore) ListDocuments(ctx context.Context, q adminListQuery) ([]adminDocumentRow, int64, error) {
	var total int64
	if err := documentFilter(s.db.WithContext(ctx), q).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := documentFilter(s.db.WithContext(ctx), q).
		Select(`documents.*, workspaces.name as workspace_name, projects.name as project_name, user_profiles.username as creator_name`).
		Order(q.orderClause())
	if q.Paginated {
		rows = rows.Limit(q.Limit).Offset(q.Offset)
	}
	var results []adminDocumentRow
	if err := rows.Scan(&results).Error; err != nil {
		return nil, 0, err
	}
	return results, total, nil
}

func (s *gormAdminStore) DeleteDocument(ctx context.Context, documentID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.Document{}).Where("id = ?", documentID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errDocumentNotFound
		}
		if err := tx.Exec(`delete from document_versions where document_id = ?`, documentID).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Document{}, "id = ?", documentID).Error
	})
}
