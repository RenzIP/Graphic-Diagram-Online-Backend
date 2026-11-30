package handler

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

const (
	adminDefaultLimit = 20
	adminMaxLimit     = 100
	adminMaxQueryLen  = 200
)

// adminListQuery membawa parameter server yang opsional. Paginated=false
// berarti tidak ada parameter sama sekali dan handler memakai bentuk lama.
type adminListQuery struct {
	Limit     int
	Offset    int
	Q         string
	Role      string
	DocType   string
	Sort      string
	Order     string
	Paginated bool
}

func (q adminListQuery) orderClause() string {
	return q.Sort + " " + q.Order
}

func parseAdminListQuery(c *fiber.Ctx, sortColumns map[string]string) (adminListQuery, *pkg.AppError) {
	queries := c.Queries()
	query := adminListQuery{
		Limit:  adminDefaultLimit,
		Offset: 0,
		Sort:   "created_at",
		Order:  "desc",
	}
	for _, key := range []string{"limit", "offset", "q", "role", "type", "sort", "order"} {
		if _, ok := queries[key]; ok {
			query.Paginated = true
		}
	}

	if raw, ok := queries["limit"]; ok && strings.TrimSpace(raw) != "" {
		value, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || value < 1 || value > adminMaxLimit {
			return query, pkg.ErrBadRequest.WithMessage("Batas hasil harus antara 1 dan 100.")
		}
		query.Limit = value
	}
	if raw, ok := queries["offset"]; ok && strings.TrimSpace(raw) != "" {
		value, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || value < 0 {
			return query, pkg.ErrBadRequest.WithMessage("Offset tidak boleh negatif.")
		}
		query.Offset = value
	}
	query.Q = strings.TrimSpace(queries["q"])
	if len(query.Q) > adminMaxQueryLen {
		return query, pkg.ErrBadRequest.WithMessage("Pencarian terlalu panjang.")
	}
	query.Role = strings.ToLower(strings.TrimSpace(queries["role"]))
	if query.Role != "" && query.Role != "admin" && query.Role != "user" {
		return query, pkg.ErrBadRequest.WithMessage("Filter peran hanya boleh admin atau user.")
	}
	query.DocType = strings.ToLower(strings.TrimSpace(queries["type"]))
	if query.DocType != "" {
		switch query.DocType {
		case "flowchart", "erd", "usecase", "sequence", "mindmap", "blank":
		default:
			return query, pkg.ErrBadRequest.WithMessage("Jenis diagram tidak dikenal.")
		}
	}

	if raw, ok := queries["sort"]; ok && strings.TrimSpace(raw) != "" {
		column, ok := sortColumns[strings.ToLower(strings.TrimSpace(raw))]
		if !ok {
			return query, pkg.ErrBadRequest.WithMessage("Urutan tidak dikenal.")
		}
		query.Sort = column
	}
	if raw, ok := queries["order"]; ok && strings.TrimSpace(raw) != "" {
		order := strings.ToLower(strings.TrimSpace(raw))
		if order != "asc" && order != "desc" {
			return query, pkg.ErrBadRequest.WithMessage("Arah urutan hanya boleh asc atau desc.")
		}
		query.Order = order
	}
	return query, nil
}

// escapeLike mencegah pengguna memakai % dan _ sebagai wildcard saat mencari.
func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return "%" + value + "%"
}

var userSortColumns = map[string]string{
	"created_at": "user_profiles.created_at",
	"username":   "user_profiles.username",
	"email":      "user_profiles.email",
	"role":       "user_profiles.role",
}

var workspaceSortColumns = map[string]string{
	"created_at": "workspaces.created_at",
	"name":       "workspaces.name",
	"slug":       "workspaces.slug",
}

var documentSortColumns = map[string]string{
	"created_at": "documents.created_at",
	"title":      "documents.title",
	"type":       "documents.diagram_type",
	"workspace":  "workspaces.name",
	"project":    "projects.name",
}
