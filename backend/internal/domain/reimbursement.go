// reimbursement request model

package domain

import "time"

type ReimbursementStatus string

const (
	ReimbursementStatusDraft     ReimbursementStatus = "draft"
	ReimbursementStatusCommitted ReimbursementStatus = "committed"
	ReimbursementStatusBrushup   ReimbursementStatus = "brushup"
	ReimbursementStatusApproved  ReimbursementStatus = "approved"
	ReimbursementStatusExpensed  ReimbursementStatus = "expensed"
	ReimbursementStatusFailed    ReimbursementStatus = "failed"
)

type ReimbursementRequest struct {
	ID          int64
	RequesterID int64
	Status      ReimbursementStatus
	Comments    *string
	IsActive    bool

	CreatedAt time.Time
	UpdatedAt time.Time
}
