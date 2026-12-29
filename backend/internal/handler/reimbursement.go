package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"backend/internal/domain"
	"backend/internal/service"

	"github.com/gin-gonic/gin"
)

type ReimbursementHandler struct {
	service service.ReimbursementService
}

func NewReimbursementHandler(svc service.ReimbursementService) *ReimbursementHandler {
	return &ReimbursementHandler{service: svc}
}

type ReimbursementResponse struct {
	ID          int64     `json:"id"`
	RequesterID int64     `json:"requester_id"`
	Status      string    `json:"status"`
	Comments    *string   `json:"comments"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ReimbursementLineItemResponse struct {
	LineItemID             int64  `json:"line_item_id"`
	ReimbursementRequestID *int64 `json:"reimbursement_request_id"`
	Status                 string `json:"status"`
}

type createReimbursementRequest struct {
	RequesterID int64 `json:"requester_id"`
}

type brushUpReimbursementRequest struct {
	Comments string `json:"comments"`
}

func (h *ReimbursementHandler) Create(c *gin.Context) {
	var body createReimbursementRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req, err := h.service.Create(c.Request.Context(), body.RequesterID)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusCreated, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) GetByID(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	req, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) List(c *gin.Context) {
	if raw := c.Query("requester_id"); raw != "" {
		requesterID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid requester_id"})
			return
		}
		reqs, err := h.service.ListByRequester(c.Request.Context(), requesterID)
		if err != nil {
			writeReimbursementError(c, err)
			return
		}
		c.JSON(http.StatusOK, reimbursementResponsesFrom(reqs))
		return
	}

	reqs, err := h.service.List(c.Request.Context())
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponsesFrom(reqs))
}

func (h *ReimbursementHandler) AddLineItem(c *gin.Context) {
	reimbID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	lineItemID, ok := parseIDParam(c, "lineItemID")
	if !ok {
		return
	}
	item, err := h.service.AddLineItem(c.Request.Context(), reimbID, lineItemID)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementLineItemResponseFrom(item))
}

func (h *ReimbursementHandler) RemoveLineItem(c *gin.Context) {
	reimbID, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	lineItemID, ok := parseIDParam(c, "lineItemID")
	if !ok {
		return
	}
	item, err := h.service.RemoveLineItem(c.Request.Context(), reimbID, lineItemID)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementLineItemResponseFrom(item))
}

func (h *ReimbursementHandler) Submit(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	req, err := h.service.Submit(c.Request.Context(), id)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) Approve(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	req, err := h.service.Approve(c.Request.Context(), id)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) BrushUp(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	var body brushUpReimbursementRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req, err := h.service.BrushUp(c.Request.Context(), id, body.Comments)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) Reject(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	req, err := h.service.Reject(c.Request.Context(), id)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) MarkExpensed(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	req, err := h.service.MarkExpensed(c.Request.Context(), id)
	if err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.JSON(http.StatusOK, reimbursementResponseFrom(req))
}

func (h *ReimbursementHandler) Archive(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.Archive(c.Request.Context(), id); err != nil {
		writeReimbursementError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func parseIDParam(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + name})
		return 0, false
	}
	return id, true
}

func reimbursementLineItemResponseFrom(
	item domain.LineItem,
) ReimbursementLineItemResponse {
	return ReimbursementLineItemResponse{
		LineItemID:             item.ID,
		ReimbursementRequestID: item.ReimbursementRequestID,
		Status:                 string(item.Status),
	}
}

func reimbursementResponseFrom(req domain.ReimbursementRequest) ReimbursementResponse {
	return ReimbursementResponse{
		ID:          req.ID,
		RequesterID: req.RequesterID,
		Status:      string(req.Status),
		Comments:    req.Comments,
		IsActive:    req.IsActive,
		CreatedAt:   req.CreatedAt,
		UpdatedAt:   req.UpdatedAt,
	}
}

func reimbursementResponsesFrom(
	reqs []domain.ReimbursementRequest,
) []ReimbursementResponse {
	out := make([]ReimbursementResponse, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, reimbursementResponseFrom(req))
	}
	return out
}

func writeReimbursementError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrReimbursementNotFound),
		errors.Is(err, service.ErrLineItemNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrInvalidReimbursement),
		errors.Is(err, service.ErrInvalidLineItem):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrInvalidReimbursementTransition),
		errors.Is(err, service.ErrInvalidLineItemTransition),
		errors.Is(err, service.ErrReimbursementConflict),
		errors.Is(err, service.ErrLineItemConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
