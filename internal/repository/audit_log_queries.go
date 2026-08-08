package repository

import (
	"time"

	"disbursement-platform/internal/model"
)

func (r *AuditLogRepository) List(entityID *int, action *string, dateFrom *time.Time, dateTo *time.Time, page int, limit int) ([]model.AuditLog, int64, error) {
	var logs []model.AuditLog
	q := r.db.Model(&model.AuditLog{})
	if entityID != nil {
		q = q.Where("entity_id = ?", *entityID)
	}
	if action != nil && *action != "" {
		q = q.Where("action = ?", *action)
	}
	if dateFrom != nil {
		q = q.Where("created_at >= ?", *dateFrom)
	}
	if dateTo != nil {
		q = q.Where("created_at <= ?", *dateTo)
	}

	var total int64
	q.Count(&total)

	if limit <= 0 {
		limit = 20
	}
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit
	if err := q.Order("created_at desc").Offset(offset).Limit(limit).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}
