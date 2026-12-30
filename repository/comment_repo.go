package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// CommentRepo persists document comments and reads them joined with the
// author's profile so the API can show a name/avatar without N+1 queries.
type CommentRepo struct {
	db *gorm.DB
}

func NewCommentRepo(db *gorm.DB) *CommentRepo {
	return &CommentRepo{db: db}
}

// CommentRow is the joined read model for a comment.
type CommentRow struct {
	ID           uuid.UUID
	DocumentID   uuid.UUID
	ParentID     *uuid.UUID
	NodeID       *string
	AuthorID     uuid.UUID
	AuthorName   string
	AuthorAvatar *string
	Body         string
	Mentions     model.JSONB
	Resolved     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

const commentSelect = `
	select c.id, c.document_id, c.parent_id, c.node_id, c.author_id,
		coalesce(nullif(u.full_name, ''), nullif(u.name, ''), u.username, '') as author_name,
		nullif(coalesce(nullif(u.avatar_url, ''), nullif(u.avatar, '')), '') as author_avatar,
		c.body, c.mentions, c.resolved, c.created_at, c.updated_at
	from document_comments c
	left join user_profiles u on u.id = c.author_id
`

func (r *CommentRepo) ListByDocument(ctx context.Context, documentID uuid.UUID) ([]CommentRow, *pkg.AppError) {
	var rows []CommentRow
	err := r.db.WithContext(ctx).
		Raw(commentSelect+` where c.document_id = ? order by c.created_at asc, c.id asc`, documentID).
		Scan(&rows).Error
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to list comments").WithDetails(err.Error())
	}
	return rows, nil
}

func (r *CommentRepo) FindRowByID(ctx context.Context, id uuid.UUID) (*CommentRow, *pkg.AppError) {
	row := new(CommentRow)
	err := r.db.WithContext(ctx).Raw(commentSelect+` where c.id = ?`, id).Scan(row).Error
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to fetch comment").WithDetails(err.Error())
	}
	if row.ID == uuid.Nil {
		return nil, pkg.ErrNotFound.WithMessage("comment not found")
	}
	return row, nil
}

func (r *CommentRepo) FindByID(ctx context.Context, id uuid.UUID) (*model.DocumentComment, *pkg.AppError) {
	c := new(model.DocumentComment)
	err := r.db.WithContext(ctx).First(c, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, sql.ErrNoRows) {
			return nil, pkg.ErrNotFound.WithMessage("comment not found")
		}
		return nil, pkg.ErrInternal.WithMessage("failed to fetch comment").WithDetails(err.Error())
	}
	return c, nil
}

func (r *CommentRepo) Create(ctx context.Context, c *model.DocumentComment) *pkg.AppError {
	if err := r.db.WithContext(ctx).Create(c).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to create comment").WithDetails(err.Error())
	}
	return nil
}

func (r *CommentRepo) Save(ctx context.Context, c *model.DocumentComment) *pkg.AppError {
	if err := r.db.WithContext(ctx).Save(c).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to update comment").WithDetails(err.Error())
	}
	return nil
}

// Delete removes a comment. Deleting a root thread also removes its replies.
func (r *CommentRepo) Delete(ctx context.Context, id uuid.UUID) *pkg.AppError {
	if err := r.db.WithContext(ctx).
		Where("id = ? OR parent_id = ?", id, id).
		Delete(&model.DocumentComment{}).Error; err != nil {
		return pkg.ErrInternal.WithMessage("failed to delete comment").WithDetails(err.Error())
	}
	return nil
}
