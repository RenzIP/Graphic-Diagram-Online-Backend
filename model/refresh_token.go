package model

import (
	"time"

	"github.com/google/uuid"
)

// RefreshToken stores a hashed, opaque refresh token for one login session.
// The raw token is only returned to the client; only its SHA-256 hash is kept.
type RefreshToken struct {
	ID        uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID  `json:"user_id" gorm:"type:uuid;index;not null"`
	TokenHash string     `json:"-" gorm:"column:token_hash;uniqueIndex;not null"`
	ExpiresAt time.Time  `json:"expires_at" gorm:"not null"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at" gorm:"not null;default:now()"`
}

func (RefreshToken) TableName() string {
	return "refresh_tokens"
}
