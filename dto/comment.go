package dto

import "time"

// CreateCommentReq is the body for POST /api/documents/:id/comments.
type CreateCommentReq struct {
	Body     string   `json:"body" validate:"required,min=1,max=2000"`
	NodeID   *string  `json:"node_id"`
	ParentID *string  `json:"parent_id"`
	Mentions []string `json:"mentions"`
}

// UpdateCommentReq is the body for PUT /api/comments/:id.
// Body edits are limited to the author; resolved may be toggled by any member.
type UpdateCommentReq struct {
	Body     *string `json:"body" validate:"omitempty,min=1,max=2000"`
	Resolved *bool   `json:"resolved"`
}

// CommentResp is a single comment with author display details joined in.
type CommentResp struct {
	ID           string    `json:"id"`
	DocumentID   string    `json:"document_id"`
	ParentID     *string   `json:"parent_id"`
	NodeID       *string   `json:"node_id"`
	AuthorID     string    `json:"author_id"`
	AuthorName   string    `json:"author_name"`
	AuthorAvatar *string   `json:"author_avatar"`
	Body         string    `json:"body"`
	Mentions     []string  `json:"mentions"`
	Resolved     bool      `json:"resolved"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CommentListResp is the response for GET /api/documents/:id/comments.
type CommentListResp struct {
	Data []CommentResp `json:"data"`
}
