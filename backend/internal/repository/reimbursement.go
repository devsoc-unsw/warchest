// thin wrapper over sqlc queries, maps rows to the domain model, no rules here

package repository

import (
	"context"
	"errors"

	"backend/db"
	"backend/internal/domain"

	"github.com/jackc/pgx/v5"
)

var (
	ErrReimbursementNotFound = errors.New("reimbursement request row not found")
	ErrReimbursementConflict = errors.New(
		"reimbursement request changed since it was read",
	)
)

type ReimbursementRepository interface {
	GetByID(ctx context.Context, id int64) (domain.ReimbursementRequest, error)
	List(ctx context.Context) ([]domain.ReimbursementRequest, error)
	ListByRequesterID(
		ctx context.Context,
		requesterID int64,
	) ([]domain.ReimbursementRequest, error)
	Create(ctx context.Context, requesterID int64) (domain.ReimbursementRequest, error)
	Update(
		ctx context.Context,
		req domain.ReimbursementRequest,
	) (domain.ReimbursementRequest, error)
	Archive(ctx context.Context, id int64) error
}

type reimbursementRepositoryImpl struct {
	queries *db.Queries
}

func NewReimbursementRepository(queries *db.Queries) ReimbursementRepository {
	return &reimbursementRepositoryImpl{queries: queries}
}

func (r *reimbursementRepositoryImpl) GetByID(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	row, err := r.queries.GetReimbursementRequestByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ReimbursementRequest{}, ErrReimbursementNotFound
		}
		return domain.ReimbursementRequest{}, err
	}
	return reimbursementFromRow(row), nil
}

func (r *reimbursementRepositoryImpl) List(
	ctx context.Context,
) ([]domain.ReimbursementRequest, error) {
	rows, err := r.queries.ListReimbursementRequests(ctx)
	if err != nil {
		return nil, err
	}
	return reimbursementsFromRows(rows), nil
}

func (r *reimbursementRepositoryImpl) ListByRequesterID(
	ctx context.Context,
	requesterID int64,
) ([]domain.ReimbursementRequest, error) {
	rows, err := r.queries.ListReimbursementRequestsByRequesterID(ctx, requesterID)
	if err != nil {
		return nil, err
	}
	return reimbursementsFromRows(rows), nil
}

func (r *reimbursementRepositoryImpl) Create(
	ctx context.Context,
	requesterID int64,
) (domain.ReimbursementRequest, error) {
	row, err := r.queries.CreateReimbursementRequest(ctx, requesterID)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	return reimbursementFromRow(row), nil
}

func (r *reimbursementRepositoryImpl) Update(
	ctx context.Context,
	req domain.ReimbursementRequest,
) (domain.ReimbursementRequest, error) {
	row, err := r.queries.UpdateReimbursementRequest(
		ctx,
		db.UpdateReimbursementRequestParams{
			ID:        req.ID,
			Status:    db.ReimbursementRequestStatus(req.Status),
			Comments:  textFrom(req.Comments),
			IsActive:  req.IsActive,
			UpdatedAt: timestamptzFrom(req.UpdatedAt),
		},
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ReimbursementRequest{}, ErrReimbursementConflict
		}
		return domain.ReimbursementRequest{}, err
	}
	return reimbursementFromRow(row), nil
}

func (r *reimbursementRepositoryImpl) Archive(
	ctx context.Context,
	id int64,
) error {
	return r.queries.ArchiveReimbursementRequest(ctx, id)
}

func reimbursementFromRow(row db.ReimbursementRequest) domain.ReimbursementRequest {
	return domain.ReimbursementRequest{
		ID:          row.ID,
		RequesterID: row.RequesterID,
		Status:      domain.ReimbursementStatus(row.Status),
		Comments:    stringPtr(row.Comments),
		IsActive:    row.IsActive,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}
}

func reimbursementsFromRows(
	rows []db.ReimbursementRequest,
) []domain.ReimbursementRequest {
	out := make([]domain.ReimbursementRequest, 0, len(rows))
	for _, row := range rows {
		out = append(out, reimbursementFromRow(row))
	}
	return out
}
