// Reimbursement request routes.

package router

import (
	"backend/internal/handler"

	"github.com/gin-gonic/gin"
)

func RegisterReimbursementRoutes(r gin.IRouter, h *handler.ReimbursementHandler) {
	reimbursements := r.Group("/reimbursement-requests")
	{
		reimbursements.POST("", h.Create)
		reimbursements.GET("", h.List)
		reimbursements.GET("/:id", h.GetByID)
		reimbursements.DELETE("/:id", h.Archive)

		reimbursements.POST("/:id/line-items/:lineItemID", h.AddLineItem)
		reimbursements.DELETE("/:id/line-items/:lineItemID", h.RemoveLineItem)

		reimbursements.POST("/:id/submit", h.Submit)
		reimbursements.POST("/:id/approve", h.Approve)
		reimbursements.POST("/:id/brushup", h.BrushUp)
		reimbursements.POST("/:id/reject", h.Reject)
		reimbursements.POST("/:id/expense", h.MarkExpensed)
	}
}
