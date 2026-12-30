package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/dto"
	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
	"github.com/RenzIP/Graphic-Diagram-Online/repository"
)

const (
	maxCommentBody     = 2000
	maxCommentMentions = 20
)

// CommentService handles document discussion rooms: diagram-level chat
// comments and threads anchored to a node. Any workspace member (including
// viewers) may comment; authorship rules only gate editing/deleting.
type CommentService struct {
	commentRepo *repository.CommentRepo
	docRepo     *repository.DocumentRepo
	wsSvc       *WorkspaceService
}

func NewCommentService(commentRepo *repository.CommentRepo, docRepo *repository.DocumentRepo, wsSvc *WorkspaceService) *CommentService {
	return &CommentService{commentRepo: commentRepo, docRepo: docRepo, wsSvc: wsSvc}
}

func (s *CommentService) authorize(ctx context.Context, userID, docID uuid.UUID) (*model.Document, string, *pkg.AppError) {
	doc, appErr := s.docRepo.FindByID(ctx, docID)
	if appErr != nil {
		return nil, "", appErr
	}
	role, appErr := s.wsSvc.RequireMembership(ctx, doc.WorkspaceID, userID)
	if appErr != nil {
		return nil, "", appErr
	}
	return doc, role, nil
}

// List returns every comment in a document ordered oldest first.
func (s *CommentService) List(ctx context.Context, userID, docID uuid.UUID) (*dto.CommentListResp, *pkg.AppError) {
	if _, _, appErr := s.authorize(ctx, userID, docID); appErr != nil {
		return nil, appErr
	}
	rows, appErr := s.commentRepo.ListByDocument(ctx, docID)
	if appErr != nil {
		return nil, appErr
	}
	items := make([]dto.CommentResp, 0, len(rows))
	for i := range rows {
		items = append(items, toCommentResp(&rows[i]))
	}
	return &dto.CommentListResp{Data: items}, nil
}

// Members returns the workspace members of a document's workspace so the
// comment composer can offer @mention suggestions. Any document member may
// read the list, mirroring GET /workspaces/:id/members.
func (s *CommentService) Members(ctx context.Context, userID, docID uuid.UUID) (*dto.MemberListResp, *pkg.AppError) {
	doc, _, appErr := s.authorize(ctx, userID, docID)
	if appErr != nil {
		return nil, appErr
	}
	return s.wsSvc.ListMembers(ctx, userID, doc.WorkspaceID)
}

// Create adds a diagram-level comment, a node-anchored thread, or a reply.
func (s *CommentService) Create(ctx context.Context, userID, docID uuid.UUID, req dto.CreateCommentReq) (*dto.CommentResp, *pkg.AppError) {
	if appErr := pkg.Validate(req); appErr != nil {
		return nil, appErr
	}
	body := strings.TrimSpace(req.Body)
	if body == "" {
		return nil, pkg.ErrUnprocessable.WithMessage("validation failed").WithDetails("body is required")
	}
	if len([]rune(body)) > maxCommentBody {
		return nil, pkg.ErrUnprocessable.WithMessage("validation failed").WithDetails("body must be at most 2000 characters")
	}

	doc, _, appErr := s.authorize(ctx, userID, docID)
	if appErr != nil {
		return nil, appErr
	}

	now := time.Now().UTC()
	comment := &model.DocumentComment{
		ID:         uuid.New(),
		DocumentID: doc.ID,
		AuthorID:   userID,
		Body:       body,
		Resolved:   false,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if req.NodeID != nil {
		if nodeID := strings.TrimSpace(*req.NodeID); nodeID != "" {
			if len(nodeID) > 200 {
				return nil, pkg.ErrUnprocessable.WithMessage("validation failed").WithDetails("node_id must be at most 200 characters")
			}
			comment.NodeID = &nodeID
		}
	}

	// Replies always attach to a root thread in the same document.
	if req.ParentID != nil && strings.TrimSpace(*req.ParentID) != "" {
		parentID, err := uuid.Parse(strings.TrimSpace(*req.ParentID))
		if err != nil {
			return nil, pkg.ErrBadRequest.WithMessage("invalid parent_id")
		}
		parent, appErr := s.commentRepo.FindByID(ctx, parentID)
		if appErr != nil {
			return nil, appErr
		}
		if parent.DocumentID != doc.ID {
			return nil, pkg.ErrBadRequest.WithMessage("parent comment belongs to another document")
		}
		root := parent
		if parent.ParentID != nil {
			root, appErr = s.commentRepo.FindByID(ctx, *parent.ParentID)
			if appErr != nil {
				return nil, appErr
			}
		}
		comment.ParentID = &root.ID
		// Inherit the thread anchor so replies stay attached to the same node.
		if comment.NodeID == nil && root.NodeID != nil {
			comment.NodeID = root.NodeID
		}
		// Replying to a resolved thread reopens it.
		if root.Resolved {
			root.Resolved = false
			root.UpdatedAt = now
			if appErr := s.commentRepo.Save(ctx, root); appErr != nil {
				return nil, appErr
			}
		}
	}

	mentions := normalizeMentions(req.Mentions)
	mentionsJSON, err := json.Marshal(mentions)
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to encode mentions")
	}
	comment.Mentions = model.JSONB(mentionsJSON)

	if appErr := s.commentRepo.Create(ctx, comment); appErr != nil {
		return nil, appErr
	}

	row, appErr := s.commentRepo.FindRowByID(ctx, comment.ID)
	if appErr != nil {
		return nil, appErr
	}
	resp := toCommentResp(row)
	return &resp, nil
}

// Update edits a comment body (author only) or toggles thread resolution
// (any workspace member). Resolving a reply applies to its root thread.
func (s *CommentService) Update(ctx context.Context, userID, commentID uuid.UUID, req dto.UpdateCommentReq) (*dto.CommentResp, *pkg.AppError) {
	if req.Body == nil && req.Resolved == nil {
		return nil, pkg.ErrBadRequest.WithMessage("body or resolved is required")
	}
	comment, appErr := s.commentRepo.FindByID(ctx, commentID)
	if appErr != nil {
		return nil, appErr
	}
	if _, _, appErr := s.authorize(ctx, userID, comment.DocumentID); appErr != nil {
		return nil, appErr
	}

	target := comment
	if req.Resolved != nil && comment.ParentID != nil {
		root, appErr := s.commentRepo.FindByID(ctx, *comment.ParentID)
		if appErr != nil {
			return nil, appErr
		}
		target = root
	}

	if req.Body != nil {
		if comment.AuthorID != userID {
			return nil, pkg.ErrForbidden.WithMessage("only the author can edit this comment")
		}
		body := strings.TrimSpace(*req.Body)
		if body == "" {
			return nil, pkg.ErrUnprocessable.WithMessage("validation failed").WithDetails("body is required")
		}
		if len([]rune(body)) > maxCommentBody {
			return nil, pkg.ErrUnprocessable.WithMessage("validation failed").WithDetails("body must be at most 2000 characters")
		}
		comment.Body = body
		comment.UpdatedAt = time.Now().UTC()
		if appErr := s.commentRepo.Save(ctx, comment); appErr != nil {
			return nil, appErr
		}
	}

	if req.Resolved != nil && target.Resolved != *req.Resolved {
		target.Resolved = *req.Resolved
		target.UpdatedAt = time.Now().UTC()
		if appErr := s.commentRepo.Save(ctx, target); appErr != nil {
			return nil, appErr
		}
	}

	rowID := comment.ID
	if req.Resolved != nil {
		rowID = target.ID
	}
	row, appErr := s.commentRepo.FindRowByID(ctx, rowID)
	if appErr != nil {
		return nil, appErr
	}
	resp := toCommentResp(row)
	return &resp, nil
}

// Delete removes a comment. Only its author or a workspace owner may delete.
// Deleting a root thread also removes all of its replies.
func (s *CommentService) Delete(ctx context.Context, userID, commentID uuid.UUID) (*dto.CommentResp, *pkg.AppError) {
	comment, appErr := s.commentRepo.FindByID(ctx, commentID)
	if appErr != nil {
		return nil, appErr
	}
	_, role, appErr := s.authorize(ctx, userID, comment.DocumentID)
	if appErr != nil {
		return nil, appErr
	}
	if comment.AuthorID != userID && role != "owner" {
		return nil, pkg.ErrForbidden.WithMessage("only the author or a workspace owner can delete this comment")
	}
	row, appErr := s.commentRepo.FindRowByID(ctx, comment.ID)
	if appErr != nil {
		return nil, appErr
	}
	if appErr := s.commentRepo.Delete(ctx, comment.ID); appErr != nil {
		return nil, appErr
	}
	resp := toCommentResp(row)
	return &resp, nil
}

func normalizeMentions(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, m := range raw {
		id, err := uuid.Parse(strings.TrimSpace(m))
		if err != nil {
			continue
		}
		clean := id.String()
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
		if len(out) >= maxCommentMentions {
			break
		}
	}
	return out
}

func toCommentResp(row *repository.CommentRow) dto.CommentResp {
	mentions := make([]string, 0)
	if len(row.Mentions) > 0 {
		_ = json.Unmarshal([]byte(row.Mentions), &mentions)
	}
	if mentions == nil {
		mentions = make([]string, 0)
	}
	resp := dto.CommentResp{
		ID:           row.ID.String(),
		DocumentID:   row.DocumentID.String(),
		AuthorID:     row.AuthorID.String(),
		AuthorName:   row.AuthorName,
		AuthorAvatar: row.AuthorAvatar,
		Body:         row.Body,
		Mentions:     mentions,
		Resolved:     row.Resolved,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
	if row.ParentID != nil {
		s := row.ParentID.String()
		resp.ParentID = &s
	}
	if row.NodeID != nil {
		n := *row.NodeID
		resp.NodeID = &n
	}
	return resp
}
