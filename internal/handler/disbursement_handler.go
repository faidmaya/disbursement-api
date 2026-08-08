package handler

import (
	"fmt"
	"net/http"
	"strings"

	"disbursement-platform/internal/dto"
	"disbursement-platform/internal/service"

	"github.com/gin-gonic/gin"
)

type DisbursementHandler struct {
	disbursementService *service.DisbursementService
}

func NewDisbursementHandler(
	disbursementService *service.DisbursementService,
) *DisbursementHandler {

	return &DisbursementHandler{
		disbursementService: disbursementService,
	}
}

func (h *DisbursementHandler) Create(c *gin.Context) {

	var req dto.CreateDisbursementRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	idempotencyKey := c.GetHeader("Idempotency-Key")
	usernameVal, _ := c.Get("username")
	createdBy, _ := usernameVal.(string)

	disb, replayed, cached, err := h.disbursementService.CreateDisbursement(
		req,
		idempotencyKey,
		createdBy,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	if replayed && cached != nil {
		// return cached response body as-is
		c.Writer.Header().Set("X-Idempotent-Replayed", "true")
		status := cached.ResponseCode
		if status == 0 {
			status = http.StatusOK
		}
		c.Data(status, "application/json", cached.ResponseBody)
		return
	}

	// normal response
	resp := dto.DisbursementResponse{
		DisbursementID: disb.DisbursementID,
		RecipientName:  disb.RecipientName,
		BankCode:       disb.BankCode,
		AccountNumber:  disb.AccountNumber,
		Amount:         disb.Amount,
		AdminFee:       disb.AdminFee,
		Status:         disb.Status,
		CreatedBy:      disb.CreatedBy,
		CreatedAt:      disb.CreatedAt,
		UpdatedAt:      disb.UpdatedAt,
	}

	// also set idempotency replay header false (absent) and send created
	c.JSON(http.StatusCreated, gin.H{
    "success": true,
    "data":    resp,
})
}

func (h *DisbursementHandler) Approve(c *gin.Context) {

	disbursementID := c.Param("id")

	var req dto.ApproveDisbursementRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	usernameVal, _ := c.Get("username")
	username, _ := usernameVal.(string)

	err := h.disbursementService.ApproveDisbursement(
		disbursementID,
		req,
		username,
	)

	if err != nil {
    // optimistic lock conflict -> 409
    if strings.Contains(err.Error(), "version conflict") {
        c.JSON(http.StatusConflict, gin.H{
            "error": err.Error(),
        })
        return
    }
    // other business errors -> 400
    c.JSON(http.StatusBadRequest, gin.H{
        "error": err.Error(),
    })
    return
}

	c.JSON(http.StatusOK, gin.H{
		"message": "disbursement updated",
	})
}

func (h *DisbursementHandler) Delete(c *gin.Context) {
	id := c.Param("id")

	err := h.disbursementService.DeleteDisbursement(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// BatchCreate handles creating multiple disbursements in one request (partial success allowed)
func (h *DisbursementHandler) BatchCreate(c *gin.Context) {
	var reqs []dto.CreateDisbursementRequest
	if err := c.ShouldBindJSON(&reqs); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	usernameVal, _ := c.Get("username")
	createdBy, _ := usernameVal.(string)

	type itemResp struct {
		Index  int         `json:"index"`
		ID     string      `json:"id,omitempty"`
		Error  string      `json:"error,omitempty"`
	}

	results := make([]itemResp, 0, len(reqs))
	for i, r := range reqs {
		// for batch we do not require idempotency but individual items could include it in note or so
		d, _, _, err := h.disbursementService.CreateDisbursement(r, "", createdBy)
		if err != nil {
			results = append(results, itemResp{Index: i, Error: err.Error()})
			continue
		}
		results = append(results, itemResp{Index: i, ID: d.DisbursementID})
	}

	c.JSON(http.StatusMultiStatus, gin.H{"results": results})
}

func (h *DisbursementHandler) List(c *gin.Context) {
	page := 1
	limit := 20
	// parse query params
	if p := c.Query("page"); p != "" {
		fmt.Sscan(p, &page)
	}
	if l := c.Query("limit"); l != "" {
		fmt.Sscan(l, &limit)
	}
	search := c.Query("search")
	status := c.Query("status")
	dateFrom := c.Query("date_from")
	dateTo := c.Query("date_to")
	sortBy := c.DefaultQuery("sort_by", "created_at")
	sortOrder := c.DefaultQuery("sort_order", "desc")

	items, total, err := h.disbursementService.ListDisbursements(page, limit, search, status, dateFrom, dateTo, sortBy, sortOrder)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// build response
	data := make([]dto.DisbursementResponse, 0, len(items))
	for _, it := range items {
		var approvedBy string
		if it.ApprovedBy != nil {
			approvedBy = *it.ApprovedBy
		}
		var note string
		if it.Note != nil {
			note = *it.Note
		}
		data = append(data, dto.DisbursementResponse{
			DisbursementID: it.DisbursementID,
			RecipientName:  it.RecipientName,
			BankCode:       it.BankCode,
			AccountNumber:  it.AccountNumber,
			Amount:         it.Amount,
			AdminFee:       it.AdminFee,
			Status:         it.Status,
			CreatedBy:      it.CreatedBy,
			ApprovedBy:     approvedBy,
			Note:           note,
			CreatedAt:      it.CreatedAt,
			UpdatedAt:      it.UpdatedAt,
		})
	}

	meta := gin.H{
		"page": page,
		"limit": limit,
		"total": total,
		"total_pages": (total + int64(limit) - 1) / int64(limit),
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "data": data, "meta": meta})
}

func (h *DisbursementHandler) Get(c *gin.Context) {
	id := c.Param("id")
	it, err := h.disbursementService.GetByDisbursementID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	var approvedBy string
	if it.ApprovedBy != nil { approvedBy = *it.ApprovedBy }
	var note string
	if it.Note != nil { note = *it.Note }
	resp := dto.DisbursementResponse{
		DisbursementID: it.DisbursementID,
		RecipientName: it.RecipientName,
		BankCode: it.BankCode,
		AccountNumber: it.AccountNumber,
		Amount: it.Amount,
		AdminFee: it.AdminFee,
		Status: it.Status,
		CreatedBy: it.CreatedBy,
		ApprovedBy: approvedBy,
		Note: note,
		CreatedAt: it.CreatedAt,
		UpdatedAt: it.UpdatedAt,
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": resp})
}
