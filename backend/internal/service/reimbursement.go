// reimbursement request lifecycle, state machine, and line-item coordination

package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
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

type reimbTransitionRule struct {
	allowedFrom    []domain.ReimbursementStatus
	requireItems   bool
	lineItemTarget *domain.LineItemStatus
}

func lineItemStatusPtr(s domain.LineItemStatus) *domain.LineItemStatus {
	return &s
}

var reimbursementTransitions = map[domain.ReimbursementStatus]reimbTransitionRule{
	domain.ReimbursementStatusCommitted: {
		allowedFrom: []domain.ReimbursementStatus{
			domain.ReimbursementStatusDraft,
			domain.ReimbursementStatusBrushup,
		},
		requireItems:   true,
		lineItemTarget: lineItemStatusPtr(domain.LineItemStatusReimbPending),
	},
	domain.ReimbursementStatusApproved: {
		allowedFrom: []domain.ReimbursementStatus{
			domain.ReimbursementStatusCommitted,
		},
		lineItemTarget: lineItemStatusPtr(domain.LineItemStatusReimbApproved),
	},
	domain.ReimbursementStatusBrushup: {
		allowedFrom: []domain.ReimbursementStatus{
			domain.ReimbursementStatusCommitted,
		},
		lineItemTarget: lineItemStatusPtr(domain.LineItemStatusReimbDraft),
	},
	domain.ReimbursementStatusFailed: {
		allowedFrom: []domain.ReimbursementStatus{
			domain.ReimbursementStatusCommitted,
		},
		lineItemTarget: lineItemStatusPtr(domain.LineItemStatusReimbRejected),
	},
	domain.ReimbursementStatusExpensed: {
		allowedFrom: []domain.ReimbursementStatus{
			domain.ReimbursementStatusApproved,
		},
	},
}

// ReimbursementTxRunner runs multi-write reimbursement operations in one DB tx.
type ReimbursementTxRunner interface {
	WithinTx(
		ctx context.Context,
		fn func(repo repository.ReimbursementRepository, li LineItemService) error,
	) error
}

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
	txRunner ReimbursementTxRunner
}

func NewReimbursementService(
	repo repository.ReimbursementRepository,
	lineItem LineItemService,
	txRunner ...ReimbursementTxRunner,
) ReimbursementService {
	var runner ReimbursementTxRunner
	if len(txRunner) > 0 {
		runner = txRunner[0]
	}
	return &reimbursementServiceImpl{
		repo:     repo,
		lineItem: lineItem,
		txRunner: runner,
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
	return getReimbursementByID(ctx, s.repo, id)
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
	req, err := getActiveReimbursement(ctx, s.repo, reimbID)
	if err != nil {
		return domain.LineItem{}, err
	}
	if !isEditableReimbursement(req.Status) {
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
	req, err := getActiveReimbursement(ctx, s.repo, reimbID)
	if err != nil {
		return domain.LineItem{}, err
	}
	if !isEditableReimbursement(req.Status) {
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
	return s.transition(ctx, id, domain.ReimbursementStatusCommitted, nil)
}

func (s *reimbursementServiceImpl) Approve(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	return s.transition(ctx, id, domain.ReimbursementStatusApproved, nil)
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
	return s.transition(ctx, id, domain.ReimbursementStatusBrushup, &comments)
}

func (s *reimbursementServiceImpl) Reject(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	return s.transition(ctx, id, domain.ReimbursementStatusFailed, nil)
}

func (s *reimbursementServiceImpl) MarkExpensed(
	ctx context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	return s.transition(ctx, id, domain.ReimbursementStatusExpensed, nil)
}

func (s *reimbursementServiceImpl) Archive(ctx context.Context, id int64) error {
	return s.runTx(
		ctx,
		func(repo repository.ReimbursementRepository, li LineItemService) error {
			req, err := getActiveReimbursement(ctx, repo, id)
			if err != nil {
				return err
			}
			if !isEditableReimbursement(req.Status) {
				return fmt.Errorf(
					"%w: reimbursement %d is %q, can only archive in draft or brushup",
					ErrInvalidReimbursementTransition, id, req.Status,
				)
			}
			items, err := li.ListByReimbursementRequest(ctx, id)
			if err != nil {
				return err
			}
			for _, item := range items {
				_, err = li.DetachReimbursementRequest(ctx, item.ID, id)
				if err != nil {
					return err
				}
			}
			return repo.Archive(ctx, id)
		},
	)
}

func (s *reimbursementServiceImpl) transition(
	ctx context.Context,
	id int64,
	to domain.ReimbursementStatus,
	comments *string,
) (domain.ReimbursementRequest, error) {
	rule, ok := reimbursementTransitions[to]
	if !ok {
		return domain.ReimbursementRequest{}, fmt.Errorf(
			"%w: unknown target status %q",
			ErrInvalidReimbursementTransition, to,
		)
	}

	var out domain.ReimbursementRequest
	err := s.runTx(
		ctx,
		func(repo repository.ReimbursementRepository, li LineItemService) error {
			req, err := getActiveReimbursement(ctx, repo, id)
			if err != nil {
				return err
			}
			if !slices.Contains(rule.allowedFrom, req.Status) {
				return fmt.Errorf(
					"%w: reimbursement %d cannot move from %q to %q",
					ErrInvalidReimbursementTransition, id, req.Status, to,
				)
			}

			if rule.requireItems || rule.lineItemTarget != nil {
				var items []domain.LineItem
				items, err = li.ListByReimbursementRequest(ctx, id)
				if err != nil {
					return err
				}
				if rule.requireItems && len(items) == 0 {
					return fmt.Errorf(
						"%w: reimbursement %d has no line items attached",
						ErrInvalidReimbursement, id,
					)
				}
				if rule.lineItemTarget != nil {
					for _, item := range items {
						_, err = li.Transition(ctx, item.ID, *rule.lineItemTarget)
						if err != nil {
							return err
						}
					}
				}
			}

			req.Status = to
			if comments != nil {
				req.Comments = comments
			}
			out, err = updateReimbursement(ctx, repo, req)
			return err
		},
	)
	return out, err
}

func (s *reimbursementServiceImpl) runTx(
	ctx context.Context,
	fn func(repo repository.ReimbursementRepository, li LineItemService) error,
) error {
	if s.txRunner == nil {
		return fn(s.repo, s.lineItem)
	}
	return s.txRunner.WithinTx(ctx, fn)
}

func isEditableReimbursement(status domain.ReimbursementStatus) bool {
	return status == domain.ReimbursementStatusDraft ||
		status == domain.ReimbursementStatusBrushup
}

func getReimbursementByID(
	ctx context.Context,
	repo repository.ReimbursementRepository,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrReimbursementNotFound) {
			return domain.ReimbursementRequest{}, ErrReimbursementNotFound
		}
		return domain.ReimbursementRequest{}, err
	}
	return req, nil
}

func getActiveReimbursement(
	ctx context.Context,
	repo repository.ReimbursementRepository,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, err := getReimbursementByID(ctx, repo, id)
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

func updateReimbursement(
	ctx context.Context,
	repo repository.ReimbursementRepository,
	req domain.ReimbursementRequest,
) (domain.ReimbursementRequest, error) {
	updated, err := repo.Update(ctx, req)
	if err != nil {
		if errors.Is(err, repository.ErrReimbursementConflict) {
			return domain.ReimbursementRequest{}, ErrReimbursementConflict
		}
		return domain.ReimbursementRequest{}, err
	}
	return updated, nil
}
