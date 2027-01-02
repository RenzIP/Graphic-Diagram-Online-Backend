package handler

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/middleware"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
	"github.com/RenzIP/Graphic-Diagram-Online/ws"
)

// WSTicketHandler issues short-lived single-use WebSocket tickets for the
// authenticated user. Access tokens are no longer sent in the WS URL.
type WSTicketHandler struct {
	tickets ws.TicketStore
	authz   ws.Authorizer
	ttl     time.Duration
}

func NewWSTicketHandler(tickets ws.TicketStore, authz ws.Authorizer, ttl time.Duration) *WSTicketHandler {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &WSTicketHandler{tickets: tickets, authz: authz, ttl: ttl}
}

type wsTicketReq struct {
	DocumentID string `json:"document_id" validate:"required,uuid"`
}

// Issue godoc
// @Summary      Issue WebSocket ticket
// @Description  Menerbitkan tiket sekali pakai (30 detik) untuk koneksi WebSocket ke dokumen
// @Tags         documents
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body wsTicketReq true "Document ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      403  {object}  pkg.AppError
// @Router       /ws-ticket [post]
func (h *WSTicketHandler) Issue(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	var req wsTicketReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}
	if appErr := pkg.Validate(req); appErr != nil {
		return handleError(c, appErr)
	}
	docID, err := uuid.Parse(req.DocumentID)
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid document_id"))
	}

	if h.authz != nil {
		if _, err := h.authz.AuthorizeDocumentAccess(c.UserContext(), userID, docID); err != nil {
			var appErr *pkg.AppError
			if errors.As(err, &appErr) {
				return handleError(c, appErr)
			}
			return handleError(c, pkg.ErrForbidden.WithMessage("not authorized for this document"))
		}
	}

	username, _ := c.Locals("username").(string)
	ticket, err := h.tickets.Issue(c.UserContext(), ws.TicketClaims{
		UserID:     userID,
		Role:       middleware.GetRole(c),
		Username:   username,
		DocumentID: docID,
	}, h.ttl)
	if err != nil {
		return handleError(c, pkg.ErrInternal.WithMessage("failed to issue ws ticket").WithCause(err))
	}
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{
		"ticket":     ticket,
		"expires_in": int(h.ttl.Seconds()),
	})
}
