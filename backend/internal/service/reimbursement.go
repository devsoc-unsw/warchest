// reimbursement request lifecycle, state machine, and line-item coordination

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"backend/internal/domain"
	"backend/internal/repository"
)

var (
	ErrReimbursementNotFound          = errors.New("reimbursement request not found")
	ErrInvalidReimbursement           = errors.New("invalid reimbursement request")
	ErrInvalidReimbursementTransition = errors.New(
		"invalid reimbursement request transition",
	)
	ErrReimbursementConflict = errors.New(
		"reimbursement request changed concurrently",
	)
)

type ReimbursementService interface {
	Create(ctx context.Context, requesterID int64) (domain.ReimbursementRequest, error)
	GetByID(ctx context.Context, id int64) (domain.ReimbursementRequest, error)
	List(ctx context.Context) ([]domain.ReimbursementRequest, error)
	ListByRequester(
		ctx context.Context,
		requesterID int64,
	) ([]domain.ReimbursementRequest, error)

	AddLineItem(ctx context.Context, reimbID, lineItemID int64) (domain.LineItem, error)
	RemoveLineItem(
		ctx context.Context,
		reimbID, lineItemID int64,
	) (domain.LineItem, error)

	Submit(ctx context.Context, id int64) (domain.ReimbursementRequest, error)
	Approve(ctx context.Context, id int64) (domain.ReimbursementRequest, error)
	BrushUp(
		ctx context.Context,
		id int64,
		comments string,
	) (domain.ReimbursementRequest, error)
	Reject(ctx context.Context, id int64) (domain.ReimbursementRequest, error)
	MarkExpensed(ctx context.Context, id int64) (domain.ReimbursementRequest, error)
	Archive(ctx context.Context, id int64) error
}

type reimbursementServiceImpl struct {
	repo     repository.ReimbursementRepository
	lineItem LineItemService
}

func NewReimbursementService(
	repo repository.ReimbursementRepository,
	lineItem LineItemService,
) ReimbursementService {
	return &reimbursementServiceImpl{
		repo:     repo,
		lineItem: lineItem,
	}
}

func (s *reimbursementServiceImpl) Create(
	ctx context.Context,
	requesterID int64,
) (domain.ReimbursementRequest, error) {
	if requesterID <= 0 {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: requester_id must be positive, got %d",
			ErrInvalidReimbursement, requesterID,
		)
	}
	return s.repo.Create(ctx, requesterID)
}

func (s *reimbursementServiceImpl) GetByID(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrReimbursementNotFound) {
			return domain.ReimbursementRequest{}, ErrReimbursementNotFound
		}
		return domain.ReimbursementRequest{}, err
	}
	return req, nil
}

func (s *reimbursementServiceImpl) List(
	ctx context.Context,
) ([]domain.ReimbursementRequest, error) {
	return s.repo.List(ctx)
}

func (s *reimbursementServiceImpl) ListByRequester(
	ctx context.Context,
	requesterID int64,
) ([]domain.ReimbursementRequest, error) {
	if requesterID <= 0 {
		return nil, fmt.Errorf(
			"%w: requester_id must be positive, got %d",
			ErrInvalidReimbursement, requesterID,
		)
	}
	return s.repo.ListByRequesterID(ctx, requesterID)
}

func (s *reimbursementServiceImpl) AddLineItem(
	ctx context.Context,
	reimbID, lineItemID int64,
) (domain.LineItem, error) {
	req, err := s.getActive(ctx, reimbID)
	if err != nil {
		return domain.LineItem{}, err
	}
	if req.Status != domain.ReimbursementStatusDraft &&
		req.Status != domain.ReimbursementStatusBrushup {
		return domain.LineItem{}, fmt.Errorf(
			"%w: cannot add line items while reimbursement %d is %q",
			ErrInvalidReimbursementTransition, reimbID, req.Status,
		)
	}
	return s.lineItem.AttachReimbursementRequest(ctx, lineItemID, reimbID)
}

func (s *reimbursementServiceImpl) RemoveLineItem(
	ctx context.Context,
	reimbID, lineItemID int64,
) (domain.LineItem, error) {
	req, err := s.getActive(ctx, reimbID)
	if err != nil {
		return domain.LineItem{}, err
	}
	if req.Status != domain.ReimbursementStatusDraft &&
		req.Status != domain.ReimbursementStatusBrushup {
		return domain.LineItem{}, fmt.Errorf(
			"%w: cannot remove line items while reimbursement %d is %q",
			ErrInvalidReimbursementTransition, reimbID, req.Status,
		)
	}
	return s.lineItem.DetachReimbursementRequest(ctx, lineItemID, reimbID)
}

func (s *reimbursementServiceImpl) Submit(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := s.getActive(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if req.Status != domain.ReimbursementStatusDraft &&
		req.Status != domain.ReimbursementStatusBrushup {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d is %q, can only submit from draft or brushup",
			ErrInvalidReimbursementTransition, id, req.Status,
		)
	}

	items, err := s.lineItem.ListByReimbursementRequest(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if len(items) == 0 {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d has no line items attached",
			ErrInvalidReimbursement, id,
		)
	}

	for _, item := range items {
		_, err = s.lineItem.Transition(
			ctx, item.ID, domain.LineItemStatusReimbPending,
		)
		if err != nil {
			return domain.ReimbursementRequest{}, err
		}
	}

	req.Status = domain.ReimbursementStatusCommitted
	return s.update(ctx, req)
}

func (s *reimbursementServiceImpl) Approve(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := s.getActive(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if req.Status != domain.ReimbursementStatusCommitted {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d is %q, can only approve from committed",
			ErrInvalidReimbursementTransition, id, req.Status,
		)
	}

	items, err := s.lineItem.ListByReimbursementRequest(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	for _, item := range items {
		_, err = s.lineItem.Transition(
			ctx, item.ID, domain.LineItemStatusReimbApproved,
		)
		if err != nil {
			return domain.ReimbursementRequest{}, err
		}
	}

	req.Status = domain.ReimbursementStatusApproved
	return s.update(ctx, req)
}

func (s *reimbursementServiceImpl) BrushUp(
	ctx context.Context,
	id int64,
	comments string,
) (domain.ReimbursementRequest, error) {
	comments = strings.TrimSpace(comments)
	if comments == "" {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: brushup comments cannot be empty",
			ErrInvalidReimbursement,
		)
	}
	req, err := s.getActive(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if req.Status != domain.ReimbursementStatusCommitted {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d is %q, can only brushup from committed",
			ErrInvalidReimbursementTransition, id, req.Status,
		)
	}

	items, err := s.lineItem.ListByReimbursementRequest(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	for _, item := range items {
		_, err = s.lineItem.Transition(
			ctx, item.ID, domain.LineItemStatusReimbDraft,
		)
		if err != nil {
			return domain.ReimbursementRequest{}, err
		}
	}

	req.Status = domain.ReimbursementStatusBrushup
	req.Comments = &comments
	return s.update(ctx, req)
}

func (s *reimbursementServiceImpl) Reject(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := s.getActive(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if req.Status != domain.ReimbursementStatusCommitted {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d is %q, can only reject from committed",
			ErrInvalidReimbursementTransition, id, req.Status,
		)
	}

	items, err := s.lineItem.ListByReimbursementRequest(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	for _, item := range items {
		_, err = s.lineItem.Transition(
			ctx, item.ID, domain.LineItemStatusReimbRejected,
		)
		if err != nil {
			return domain.ReimbursementRequest{}, err
		}
	}

	req.Status = domain.ReimbursementStatusFailed
	return s.update(ctx, req)
}

func (s *reimbursementServiceImpl) MarkExpensed(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := s.getActive(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if req.Status != domain.ReimbursementStatusApproved {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d is %q, can only mark expensed from approved",
			ErrInvalidReimbursementTransition, id, req.Status,
		)
	}

	req.Status = domain.ReimbursementStatusExpensed
	return s.update(ctx, req)
}

func (s *reimbursementServiceImpl) Archive(ctx context.Context, id int64) error {
	req, err := s.getActive(ctx, id)
	if err != nil {
		return err
	}
	if req.Status != domain.ReimbursementStatusDraft &&
		req.Status != domain.ReimbursementStatusBrushup {
		return fmt.Errorf(
			"%w: reimbursement %d is %q, can only archive in draft or brushup",
			ErrInvalidReimbursementTransition, id, req.Status,
		)
	}

	items, err := s.lineItem.ListByReimbursementRequest(ctx, id)
	if err != nil {
		return err
	}
	for _, item := range items {
		_, err = s.lineItem.DetachReimbursementRequest(ctx, item.ID, id)
		if err != nil {
			return err
		}
	}
	return s.repo.Archive(ctx, id)
}

func (s *reimbursementServiceImpl) getActive(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := s.GetByID(ctx, id)
	if err != nil {
		return domain.ReimbursementRequest{}, err
	}
	if !req.IsActive {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: reimbursement %d is archived",
			ErrInvalidReimbursementTransition, id,
		)
	}
	return req, nil
}

func (s *reimbursementServiceImpl) update(
	ctx context.Context,
	req domain.ReimbursementRequest,
) (domain.ReimbursementRequest, error) {
	updated, err := s.repo.Update(ctx, req)
	if err != nil {
		if errors.Is(err, repository.ErrReimbursementConflict) {
			return domain.ReimbursementRequest{}, ErrReimbursementConflict
		}
		return domain.ReimbursementRequest{}, err
	}
	return updated, nil
}
