package handler

import (
	"net/http"
	"strconv"
	"time"

	"disbursement-platform/internal/repository"

	"github.com/gin-gonic/gin"
)

type AuditHandler struct {
	auditRepo repository.AuditLogRepositoryInterface
}

func NewAuditHandler(auditRepo repository.AuditLogRepositoryInterface) *AuditHandler {
	return &AuditHandler{auditRepo: auditRepo}
}

func (h *AuditHandler) List(c *gin.Context) {
	page := 1
	limit := 20
	if p := c.Query("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil { page = v }
	}
	if l := c.Query("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil { limit = v }
	}
	var entityID *int
	if e := c.Query("entity_id"); e != "" {
		// try parse int
		if v, err := strconv.Atoi(e); err == nil {
			entityID = &v
		}
	}
	action := c.Query("action")
	if action == "" { action = c.Query("action") }
	var actionPtr *string
	if action != "" { actionPtr = &action }
	var dateFrom *time.Time
	if df := c.Query("date_from"); df != "" {
		if t, err := time.Parse("2006-01-02", df); err == nil { dateFrom = &t }
	}
	var dateTo *time.Time
	if dt := c.Query("date_to"); dt != "" {
		if t, err := time.Parse("2006-01-02", dt); err == nil { dateTo = &t }
	}

	logs, total, err := h.auditRepo.List(entityID, actionPtr, dateFrom, dateTo, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// map to response
	res := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		res = append(res, gin.H{
			"id": l.ID,
			"entity_id": l.EntityID,
			"entity_type": l.EntityType,
			"action": l.Action,
			"actor": l.Actor,
			"before": l.BeforeData,
			"after": l.AfterData,
			"created_at": l.CreatedAt,
		})
	}
	meta := gin.H{"page": page, "limit": limit, "total": total, "total_pages": (total + int64(limit) - 1) / int64(limit)}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res, "meta": meta})
}
