package repository

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
)

// AuditRepo persists security audit events in the audit_logs table.
type AuditRepo struct {
	db *gorm.DB
}

func NewAuditRepo(db *gorm.DB) *AuditRepo {
	return &AuditRepo{db: db}
}

// Log inserts one audit entry. Failures are returned so middleware/handlers can
// log them without failing the user's request.
func (r *AuditRepo) Log(ctx context.Context, entry *model.AuditLog) error {
	if r == nil || r.db == nil || entry == nil {
		return nil
	}
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if len(entry.Metadata) == 0 {
		entry.Metadata = model.JSONB(`{}`)
	}
	if err := r.db.WithContext(ctx).Create(entry).Error; err != nil {
		log.Printf("[AUDIT] failed to persist action=%s: %v", entry.Action, err)
		return err
	}
	return nil
}
