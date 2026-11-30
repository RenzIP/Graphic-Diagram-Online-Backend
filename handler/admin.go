package handler

import (
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/middleware"
	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

type AdminHandler struct {
	db    *gorm.DB
	store adminStore
}

func NewAdminHandler(db *gorm.DB) *AdminHandler {
	return &AdminHandler{db: db, store: newGormAdminStore(db)}
}

// DB dipakai router untuk memasang middleware peran dari database.
func (h *AdminHandler) DB() *gorm.DB { return h.db }

func paginatedAdminResponse(c *fiber.Ctx, data any, q adminListQuery, total int64) error {
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{
		"data":   data,
		"total":  total,
		"limit":  q.Limit,
		"offset": q.Offset,
		"sort":   q.Sort,
		"order":  q.Order,
	})
}

// GetOverview godoc
// @Summary      Ringkasan sistem
// @Description  Mengembalikan jumlah pengguna, ruang kerja, proyek, dan diagram
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  map[string]int64
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /admin/overview [get]
func (h *AdminHandler) GetOverview(c *fiber.Ctx) error {
	var userCount, wsCount, projectCount, docCount int64

	if err := h.db.WithContext(c.UserContext()).Model(&model.UserProfile{}).Count(&userCount).Error; err != nil {
		return handleError(c, pkg.ErrInternal.WithMessage("Gagal menghitung pengguna."))
	}
	if err := h.db.WithContext(c.UserContext()).Model(&model.Workspace{}).Count(&wsCount).Error; err != nil {
		return handleError(c, pkg.ErrInternal.WithMessage("Gagal menghitung ruang kerja."))
	}
	if err := h.db.WithContext(c.UserContext()).Model(&model.Project{}).Count(&projectCount).Error; err != nil {
		return handleError(c, pkg.ErrInternal.WithMessage("Gagal menghitung proyek."))
	}
	if err := h.db.WithContext(c.UserContext()).Model(&model.Document{}).Count(&docCount).Error; err != nil {
		return handleError(c, pkg.ErrInternal.WithMessage("Gagal menghitung diagram."))
	}

	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{
		"users":      userCount,
		"workspaces": wsCount,
		"projects":   projectCount,
		"documents":  docCount,
	})
}

// ListUsers godoc
// @Summary      Daftar pengguna
// @Description  Daftar pengguna dengan pencarian, filter, urutan, dan paginasi opsional
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   model.UserProfile
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /admin/users [get]
func (h *AdminHandler) ListUsers(c *fiber.Ctx) error {
	q, appErr := parseAdminListQuery(c, userSortColumns)
	if appErr != nil {
		return handleError(c, appErr)
	}
	users, total, err := h.store.ListUsers(c.UserContext(), q)
	if err != nil {
		return handleError(c, storeError(err, "Gagal memuat daftar pengguna."))
	}
	if !q.Paginated {
		return pkg.WriteSuccess(c, fiber.StatusOK, users)
	}
	return paginatedAdminResponse(c, users, q, total)
}

// UpdateUserRole godoc
// @Summary      Ubah peran pengguna
// @Description  Mengubah peran menjadi admin atau user dengan pengaman akun sendiri dan admin terakhir
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "ID pengguna"
// @Param        role body      map[string]string true "Peran admin atau user"
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      404  {object}  pkg.AppError
// @Failure      409  {object}  pkg.AppError
// @Failure      422  {object}  pkg.AppError
// @Router       /admin/users/{id}/role [put]
func (h *AdminHandler) UpdateUserRole(c *fiber.Ctx) error {
	userID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("ID pengguna tidak valid."))
	}

	var body struct {
		Role string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("Isi permintaan tidak valid."))
	}
	role := strings.ToLower(strings.TrimSpace(body.Role))
	if role != "admin" && role != "user" {
		return handleError(c, pkg.ErrBadRequest.WithMessage("Peran hanya boleh admin atau user."))
	}

	if err := h.store.UpdateRole(c.UserContext(), middleware.GetUserID(c), userID, role); err != nil {
		return handleError(c, storeError(err, "Gagal mengubah peran pengguna."))
	}

	log.Printf("[Admin] Peran pengguna %s diubah menjadi %s", userID, role)
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{"message": "Peran pengguna berhasil diubah."})
}

// DeleteUser godoc
// @Summary      Hapus pengguna
// @Description  Menghapus pengguna uji beserta keanggotaan dan penulisan terkait tanpa merusak data pengguna lain
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "ID pengguna"
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      404  {object}  pkg.AppError
// @Failure      409  {object}  pkg.AppError
// @Failure      422  {object}  pkg.AppError
// @Router       /admin/users/{id} [delete]
func (h *AdminHandler) DeleteUser(c *fiber.Ctx) error {
	userID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("ID pengguna tidak valid."))
	}
	if err := h.store.DeleteUser(c.UserContext(), middleware.GetUserID(c), userID); err != nil {
		return handleError(c, storeError(err, "Gagal menghapus pengguna."))
	}

	log.Printf("[Admin] Pengguna %s dihapus", userID)
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{"message": "Pengguna berhasil dihapus."})
}

// ListWorkspaces godoc
// @Summary      Daftar ruang kerja
// @Description  Daftar ruang kerja dengan pencarian, urutan, dan paginasi opsional
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   map[string]interface{}
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /admin/workspaces [get]
func (h *AdminHandler) ListWorkspaces(c *fiber.Ctx) error {
	q, appErr := parseAdminListQuery(c, workspaceSortColumns)
	if appErr != nil {
		return handleError(c, appErr)
	}
	results, total, err := h.store.ListWorkspaces(c.UserContext(), q)
	if err != nil {
		return handleError(c, storeError(err, "Gagal memuat daftar ruang kerja."))
	}
	if !q.Paginated {
		return pkg.WriteSuccess(c, fiber.StatusOK, results)
	}
	return paginatedAdminResponse(c, results, q, total)
}

// DeleteWorkspace godoc
// @Summary      Hapus ruang kerja
// @Description  Menghapus ruang kerja beserta proyek, diagram, versi, dan keanggotaannya
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "ID ruang kerja"
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      404  {object}  pkg.AppError
// @Router       /admin/workspaces/{id} [delete]
func (h *AdminHandler) DeleteWorkspace(c *fiber.Ctx) error {
	workspaceID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("ID ruang kerja tidak valid."))
	}
	if err := h.store.DeleteWorkspace(c.UserContext(), workspaceID); err != nil {
		return handleError(c, storeError(err, "Gagal menghapus ruang kerja."))
	}

	log.Printf("[Admin] Ruang kerja %s dihapus", workspaceID)
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{"message": "Ruang kerja dan seluruh isinya berhasil dihapus."})
}

// ListDocuments godoc
// @Summary      Daftar diagram
// @Description  Daftar diagram dengan pencarian, filter jenis, urutan, dan paginasi opsional
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   map[string]interface{}
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /admin/documents [get]
func (h *AdminHandler) ListDocuments(c *fiber.Ctx) error {
	q, appErr := parseAdminListQuery(c, documentSortColumns)
	if appErr != nil {
		return handleError(c, appErr)
	}
	results, total, err := h.store.ListDocuments(c.UserContext(), q)
	if err != nil {
		return handleError(c, storeError(err, "Gagal memuat daftar diagram."))
	}
	if !q.Paginated {
		return pkg.WriteSuccess(c, fiber.StatusOK, results)
	}
	return paginatedAdminResponse(c, results, q, total)
}

// DeleteDocument godoc
// @Summary      Hapus diagram
// @Description  Menghapus diagram beserta seluruh versi riwayatnya
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      string  true  "ID diagram"
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Failure      404  {object}  pkg.AppError
// @Router       /admin/documents/{id} [delete]
func (h *AdminHandler) DeleteDocument(c *fiber.Ctx) error {
	documentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("ID diagram tidak valid."))
	}
	if err := h.store.DeleteDocument(c.UserContext(), documentID); err != nil {
		return handleError(c, storeError(err, "Gagal menghapus diagram."))
	}

	log.Printf("[Admin] Diagram %s dihapus", documentID)
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{"message": "Diagram berhasil dihapus."})
}
