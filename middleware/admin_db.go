package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// AdminRoleSource membaca keadaan peran dan status akun yang terbaru.
type AdminRoleSource interface {
	AdminAccess(ctx context.Context, userID uuid.UUID) (role, status string, found bool, err error)
}

type gormAdminRoleSource struct {
	db *gorm.DB
}

// NewDBAdminRoleSource membuat pembaca peran dari user_profiles. Tidak ada
// cache: setiap permintaan admin membaca database sekali.
func NewDBAdminRoleSource(db *gorm.DB) AdminRoleSource {
	return &gormAdminRoleSource{db: db}
}

func (s *gormAdminRoleSource) AdminAccess(ctx context.Context, userID uuid.UUID) (string, string, bool, error) {
	var row struct {
		Role   string `gorm:"column:role"`
		Status string `gorm:"column:status"`
	}
	if err := s.db.WithContext(ctx).
		Table("user_profiles").
		Select("role", "status").
		Where("id = ?", userID).
		Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	return row.Role, row.Status, true, nil
}

// RequireDBAdmin tetap meminta token sah dan klaim role hadir seperti
// RequireRole, lalu memastikan peran/status akun di database masih admin.
func RequireDBAdmin(source AdminRoleSource) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if GetRole(c) == "" {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("klaim peran tidak ditemukan"))
		}
		userID := GetUserID(c)
		if userID == uuid.Nil {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("identitas pengguna tidak ditemukan"))
		}
		role, status, found, err := source.AdminAccess(c.UserContext(), userID)
		if err != nil {
			return pkg.WriteError(c, pkg.ErrInternal.WithMessage("gagal memeriksa peran akun"))
		}
		if !found {
			return pkg.WriteError(c, pkg.ErrUnauthorized.WithMessage("akun tidak ditemukan atau sudah dihapus"))
		}
		if !strings.EqualFold(strings.TrimSpace(status), "active") {
			return pkg.WriteError(c, pkg.ErrForbidden.WithMessage("akun tidak aktif"))
		}
		if !strings.EqualFold(strings.TrimSpace(role), "admin") {
			return pkg.WriteError(c, pkg.ErrForbidden.WithMessage("peran admin tidak berlaku untuk akun ini"))
		}
		return c.Next()
	}
}
