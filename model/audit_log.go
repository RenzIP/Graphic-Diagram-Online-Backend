package model

import (
	"time"

	"github.com/google/uuid"
)

// AuditLog records security-relevant events: authentication attempts, access
// denials, rate-limit hits, and successful data mutations.
type AuditLog struct {
	ID         uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey"`
	CreatedAt  time.Time  `json:"created_at" gorm:"not null;index"`
	ActorID    *uuid.UUID `json:"actor_id,omitempty" gorm:"type:uuid;index"`
	ActorRole  string     `json:"actor_role,omitempty"`
	ActorLabel string     `json:"actor_label,omitempty"`
	Action     string     `json:"action" gorm:"not null;index"`
	ObjectType string     `json:"object_type,omitempty"`
	ObjectID   string     `json:"object_id,omitempty"`
	Result     string     `json:"result" gorm:"not null"`
	IP         string     `json:"ip,omitempty"`
	RequestID  string     `json:"request_id,omitempty" gorm:"index"`
	Metadata   JSONB      `json:"metadata,omitempty" gorm:"type:jsonb;not null;default:'{}'"`
}

func (AuditLog) TableName() string {
	return "audit_logs"
}
