package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// RefreshTokenRepo persists hashed refresh tokens and supports rotation.
type RefreshTokenRepo struct {
	db *gorm.DB
}

func NewRefreshTokenRepo(db *gorm.DB) *RefreshTokenRepo {
	return &RefreshTokenRepo{db: db}
}

// GenerateRefreshToken returns a cryptographically random opaque token and its
// SHA-256 hash. The raw value is never stored in the database.
func GenerateRefreshToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashRefreshToken(raw), nil
}

// HashRefreshToken hashes a raw refresh token for storage/lookup.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (r *RefreshTokenRepo) Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) *pkg.AppError {
	row := &model.RefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
	}
	if err := r.db.WithContext(ctx).Create(row).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to create refresh session").WithCause(err)
	}
	return nil
}

func (r *RefreshTokenRepo) FindByHash(ctx context.Context, tokenHash string) (*model.RefreshToken, *pkg.AppError) {
	var row model.RefreshToken
	err := r.db.WithContext(ctx).First(&row, "token_hash = ?", tokenHash).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to find refresh session").WithCause(err)
	}
	return &row, nil
}

// RotateAtomically marks oldID as revoked and inserts next in one transaction.
// If the old token was already revoked/changed by another request, rotation
// fails with ErrUnauthorized so the caller can detect token reuse.
func (r *RefreshTokenRepo) RotateAtomically(ctx context.Context, oldID uuid.UUID, next *model.RefreshToken, now time.Time) *pkg.AppError {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.RefreshToken{}).
			Where("id = ? AND revoked_at IS NULL", oldID).
			Update("revoked_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errRefreshReuse
		}
		return tx.Create(next).Error
	})
	if errors.Is(err, errRefreshReuse) {
		return pkg.ErrUnauthorized.WithMessage("refresh token already used")
	}
	if err != nil {
		return pkg.ErrInternal.WithMessage("failed to rotate refresh session").WithCause(err)
	}
	return nil
}

// RevokeAllForUser revokes every active refresh token for a user. When db is
// nil it uses the repository connection (tests/helpers may pass a tx).
func (r *RefreshTokenRepo) RevokeAllForUser(ctx context.Context, userID uuid.UUID, now time.Time) *pkg.AppError {
	return r.revokeAll(ctx, r.db, userID, now)
}

func (r *RefreshTokenRepo) revokeAll(ctx context.Context, db *gorm.DB, userID uuid.UUID, now time.Time) *pkg.AppError {
	if err := db.WithContext(ctx).
		Model(&model.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to revoke refresh sessions").WithCause(err)
	}
	return nil
}

// RevokeToken marks a single refresh token hash as revoked.
func (r *RefreshTokenRepo) RevokeToken(ctx context.Context, tokenHash string, now time.Time) *pkg.AppError {
	if err := r.db.WithContext(ctx).
		Model(&model.RefreshToken{}).
		Where("token_hash = ? AND revoked_at IS NULL", tokenHash).
		Update("revoked_at", now).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to revoke refresh session").WithCause(err)
	}
	return nil
}

var errRefreshReuse = errors.New("refresh token reuse")
