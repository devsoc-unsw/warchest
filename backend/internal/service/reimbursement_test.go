package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/internal/domain"
	"backend/internal/repository"
)

type fakeReimbursementRepo struct {
	nextID int64
	items  map[int64]domain.ReimbursementRequest
}

func newFakeReimbursementRepo() *fakeReimbursementRepo {
	return &fakeReimbursementRepo{
		nextID: 1,
		items:  make(map[int64]domain.ReimbursementRequest),
	}
}

func (f *fakeReimbursementRepo) GetByID(
	_ context.Context,
	id int64,
) (domain.ReimbursementRequest, error) {
	req, ok := f.items[id]
	if !ok {
		return domain.ReimbursementRequest{}, repository.ErrReimbursementNotFound
	}
	return req, nil
}

func (f *fakeReimbursementRepo) List(
	_ context.Context,
) ([]domain.ReimbursementRequest, error) {
	out := make([]domain.ReimbursementRequest, 0, len(f.items))
	for _, req := range f.items {
		if req.IsActive {
			out = append(out, req)
		}
	}
	return out, nil
}

func (f *fakeReimbursementRepo) ListByRequesterID(
	_ context.Context,
	requesterID int64,
) ([]domain.ReimbursementRequest, error) {
	out := make([]domain.ReimbursementRequest, 0)
	for _, req := range f.items {
		if req.IsActive && req.RequesterID == requesterID {
			out = append(out, req)
		}
	}
	return out, nil
}

func (f *fakeReimbursementRepo) Create(
	_ context.Context,
	requesterID int64,
) (domain.ReimbursementRequest, error) {
	now := time.Now().UTC()
	req := domain.ReimbursementRequest{
		ID:          f.nextID,
		RequesterID: requesterID,
		Status:      domain.ReimbursementStatusDraft,
		IsActive:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	f.nextID++
	f.items[req.ID] = req
	return req, nil
}

func (f *fakeReimbursementRepo) Update(
	_ context.Context,
	req domain.ReimbursementRequest,
) (domain.ReimbursementRequest, error) {
	stored, ok := f.items[req.ID]
	if !ok || !stored.UpdatedAt.Equal(req.UpdatedAt) {
		return domain.ReimbursementRequest{}, repository.ErrReimbursementConflict
	}
	req.UpdatedAt = stored.UpdatedAt.Add(time.Second)
	f.items[req.ID] = req
	return req, nil
}

func (f *fakeReimbursementRepo) Archive(_ context.Context, id int64) error {
	req, ok := f.items[id]
	if ok {
		req.IsActive = false
		f.items[id] = req
	}
	return nil
}

func newTestReimbursementService(
	items ...domain.LineItem,
) (ReimbursementService, LineItemService) {
	liRepo := newFakeLineItemRepo()
	liRepo.seed(items...)
	liSvc := NewLineItemService(liRepo)
	reimbRepo := newFakeReimbursementRepo()
	return NewReimbursementService(reimbRepo, liSvc), liSvc
}

func TestReimbursementLifecycle_HappyPath(t *testing.T) {
	ctx := context.Background()
	svc, liSvc := newTestReimbursementService(domain.LineItem{
		ID:                1,
		PurchaseRequestID: 10,
		Status:            domain.LineItemStatusPrApproved,
		IsActive:          true,
		ActualQuantity:    p64(2),
		ActualCostPerItem: p64(500),
		ActualUnitCost:    p64(1000),
	})

	req, err := svc.Create(ctx, 7)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if req.Status != domain.ReimbursementStatusDraft {
		t.Fatalf("status = %q, want draft", req.Status)
	}

	if _, err = svc.AddLineItem(ctx, req.ID, 1); err != nil {
		t.Fatalf("AddLineItem: %v", err)
	}

	req, err = svc.Submit(ctx, req.ID)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if req.Status != domain.ReimbursementStatusCommitted {
		t.Fatalf("status = %q, want committed", req.Status)
	}

	req, err = svc.BrushUp(ctx, req.ID, "please check receipt")
	if err != nil {
		t.Fatalf("BrushUp: %v", err)
	}
	if req.Status != domain.ReimbursementStatusBrushup {
		t.Fatalf("status = %q, want brushup", req.Status)
	}
	if req.Comments == nil || *req.Comments != "please check receipt" {
		t.Fatalf("comments = %v, want 'please check receipt'", req.Comments)
	}

	// line item should be back in reimb_draft
	li, _ := liSvc.GetByID(ctx, 1)
	if li.Status != domain.LineItemStatusReimbDraft {
		t.Fatalf("line item status = %q, want reimb_draft", li.Status)
	}

	// resubmit -> approve -> expensed
	if _, err = svc.Submit(ctx, req.ID); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if _, err = svc.Approve(ctx, req.ID); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	li, _ = liSvc.GetByID(ctx, 1)
	if li.Status != domain.LineItemStatusReimbApproved {
		t.Fatalf("line item status = %q, want reimb_approved", li.Status)
	}

	req, err = svc.MarkExpensed(ctx, req.ID)
	if err != nil {
		t.Fatalf("MarkExpensed: %v", err)
	}
	if req.Status != domain.ReimbursementStatusExpensed {
		t.Fatalf("status = %q, want expensed", req.Status)
	}
}

func TestReimbursementSubmitRequiresLineItems(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestReimbursementService()

	req, err := svc.Create(ctx, 7)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = svc.Submit(ctx, req.ID)
	if !errors.Is(err, ErrInvalidReimbursement) {
		t.Fatalf("Submit empty err = %v, want ErrInvalidReimbursement", err)
	}
}

func TestReimbursementRemoveLineItem(t *testing.T) {
	ctx := context.Background()
	svc, liSvc := newTestReimbursementService(domain.LineItem{
		ID:                1,
		PurchaseRequestID: 10,
		Status:            domain.LineItemStatusPrApproved,
		IsActive:          true,
	})

	req, _ := svc.Create(ctx, 7)
	if _, err := svc.AddLineItem(ctx, req.ID, 1); err != nil {
		t.Fatalf("AddLineItem: %v", err)
	}
	if _, err := svc.RemoveLineItem(ctx, req.ID, 1); err != nil {
		t.Fatalf("RemoveLineItem: %v", err)
	}
	li, _ := liSvc.GetByID(ctx, 1)
	if li.Status != domain.LineItemStatusPrApproved ||
		li.ReimbursementRequestID != nil {
		t.Fatalf(
			"detached line item = %+v, want pr_approved and nil reimb id",
			li,
		)
	}
}

func TestReimbursementRejectTransitionsLineItems(t *testing.T) {
	ctx := context.Background()
	svc, liSvc := newTestReimbursementService(domain.LineItem{
		ID:                1,
		PurchaseRequestID: 10,
		Status:            domain.LineItemStatusPrApproved,
		IsActive:          true,
		ActualQuantity:    p64(1),
		ActualCostPerItem: p64(100),
		ActualUnitCost:    p64(100),
	})

	req, _ := svc.Create(ctx, 7)
	if _, err := svc.AddLineItem(ctx, req.ID, 1); err != nil {
		t.Fatalf("AddLineItem: %v", err)
	}
	if _, err := svc.Submit(ctx, req.ID); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	req, err := svc.Reject(ctx, req.ID)
	if err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if req.Status != domain.ReimbursementStatusFailed {
		t.Fatalf("status = %q, want failed", req.Status)
	}
	li, _ := liSvc.GetByID(ctx, 1)
	if li.Status != domain.LineItemStatusReimbRejected {
		t.Fatalf("line item status = %q, want reimb_rejected", li.Status)
	}
}

func TestReimbursementArchiveDetachesLineItems(t *testing.T) {
	ctx := context.Background()
	svc, liSvc := newTestReimbursementService(domain.LineItem{
		ID:                1,
		PurchaseRequestID: 10,
		Status:            domain.LineItemStatusPrApproved,
		IsActive:          true,
	})

	req, _ := svc.Create(ctx, 7)
	if _, err := svc.AddLineItem(ctx, req.ID, 1); err != nil {
		t.Fatalf("AddLineItem: %v", err)
	}
	if err := svc.Archive(ctx, req.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	got, _ := svc.GetByID(ctx, req.ID)
	if got.IsActive {
		t.Fatalf("expected archived reimbursement to have IsActive=false")
	}
	li, _ := liSvc.GetByID(ctx, 1)
	if li.Status != domain.LineItemStatusPrApproved ||
		li.ReimbursementRequestID != nil {
		t.Fatalf("archive did not detach line item: %+v", li)
	}
	if _, err := svc.Submit(ctx, req.ID); !errors.Is(
		err, ErrInvalidReimbursementTransition,
	) {
		t.Fatalf(
			"Submit archived err = %v, want ErrInvalidReimbursementTransition",
			err,
		)
	}
}

func TestReimbursementInvalidTransitionsAndValidation(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestReimbursementService()

	if _, err := svc.Create(ctx, 0); !errors.Is(err, ErrInvalidReimbursement) {
		t.Fatalf("Create(0) err = %v, want ErrInvalidReimbursement", err)
	}
	req, _ := svc.Create(ctx, 7)

	if _, err := svc.Approve(ctx, req.ID); !errors.Is(
		err, ErrInvalidReimbursementTransition,
	) {
		t.Fatalf("Approve draft err = %v, want ErrInvalidReimbursementTransition", err)
	}
	if _, err := svc.BrushUp(ctx, req.ID, "   "); !errors.Is(
		err, ErrInvalidReimbursement,
	) {
		t.Fatalf("BrushUp empty err = %v, want ErrInvalidReimbursement", err)
	}
	if _, err := svc.MarkExpensed(ctx, req.ID); !errors.Is(
		err, ErrInvalidReimbursementTransition,
	) {
		t.Fatalf(
			"MarkExpensed draft err = %v, want ErrInvalidReimbursementTransition",
			err,
		)
	}
}
