package handler

import (
	"encoding/json"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/dto"
	"github.com/RenzIP/Graphic-Diagram-Online/middleware"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
	"github.com/RenzIP/Graphic-Diagram-Online/service"
	"github.com/RenzIP/Graphic-Diagram-Online/ws"
)

// CommentHandler exposes document discussion comments over REST and fans
// changes out to connected editors through the collaboration WebSocket hub.
type CommentHandler struct {
	svc *service.CommentService
	hub *ws.Hub
}

func NewCommentHandler(svc *service.CommentService, hub *ws.Hub) *CommentHandler {
	return &CommentHandler{svc: svc, hub: hub}
}

func commentToMap(resp *dto.CommentResp) map[string]interface{} {
	if resp == nil {
		return nil
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil
	}
	return out
}

func (h *CommentHandler) broadcast(resp *dto.CommentResp, msg ws.Message) {
	if h.hub == nil || resp == nil {
		return
	}
	h.hub.BroadcastToRoom(resp.DocumentID, msg, "")
}

// List returns every comment for a document.
func (h *CommentHandler) List(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	docID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid document ID"))
	}
	resp, appErr := h.svc.List(c.UserContext(), userID, docID)
	if appErr != nil {
		return handleError(c, appErr)
	}
	return pkg.WriteSuccess(c, fiber.StatusOK, resp)
}

// Members lists workspace members available for @mentions in comments.
func (h *CommentHandler) Members(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	docID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid document ID"))
	}
	resp, appErr := h.svc.Members(c.UserContext(), userID, docID)
	if appErr != nil {
		return handleError(c, appErr)
	}
	return pkg.WriteSuccess(c, fiber.StatusOK, resp)
}

// Create adds a diagram-level comment, node-anchored thread, or reply.
func (h *CommentHandler) Create(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	docID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid document ID"))
	}
	var req dto.CreateCommentReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}
	resp, appErr := h.svc.Create(c.UserContext(), userID, docID, req)
	if appErr != nil {
		return handleError(c, appErr)
	}
	h.broadcast(resp, ws.Message{
		Type:    ws.TypeCommentAdded,
		Comment: commentToMap(resp),
	})
	return pkg.WriteSuccess(c, fiber.StatusCreated, resp)
}

// Update edits a comment body or resolves/reopens a thread.
func (h *CommentHandler) Update(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	commentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid comment ID"))
	}
	var req dto.UpdateCommentReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}
	resp, appErr := h.svc.Update(c.UserContext(), userID, commentID, req)
	if appErr != nil {
		return handleError(c, appErr)
	}
	h.broadcast(resp, ws.Message{
		Type:    ws.TypeCommentUpdated,
		Comment: commentToMap(resp),
	})
	return pkg.WriteSuccess(c, fiber.StatusOK, resp)
}

// Delete removes a comment (and replies when it is a thread root).
func (h *CommentHandler) Delete(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	commentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid comment ID"))
	}
	resp, appErr := h.svc.Delete(c.UserContext(), userID, commentID)
	if appErr != nil {
		return handleError(c, appErr)
	}
	// A deleted root also removes its replies; clients mirror that cascade.
	h.broadcast(resp, ws.Message{
		Type:      ws.TypeCommentDeleted,
		CommentID: resp.ID,
	})
	return c.SendStatus(fiber.StatusNoContent)
}
