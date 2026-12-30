package model

import (
	"time"

	"github.com/google/uuid"
)

// DocumentComment is a comment or reply in a document's discussion room.
// Root comments (ParentID == nil) form threads; replies point at their root.
// NodeID is optional: when set the thread is anchored to a canvas node,
// otherwise it is a general diagram-level comment (room chat).
type DocumentComment struct {
	ID         uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey"`
	DocumentID uuid.UUID  `json:"document_id" gorm:"type:uuid;not null;index"`
	ParentID   *uuid.UUID `json:"parent_id" gorm:"type:uuid;index"`
	NodeID     *string    `json:"node_id" gorm:"type:text"`
	AuthorID   uuid.UUID  `json:"author_id" gorm:"type:uuid;not null;index"`
	Body       string     `json:"body" gorm:"type:text;not null"`
	Mentions   JSONB      `json:"mentions" gorm:"type:jsonb;not null"`
	Resolved   bool       `json:"resolved" gorm:"not null;default:false"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// TableName pins the table name used by the migration files.
func (DocumentComment) TableName() string {
	return "document_comments"
}
