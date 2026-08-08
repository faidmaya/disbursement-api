package repository

import (
	"time"

	"disbursement-platform/internal/model"

	"gorm.io/gorm"
)

type DisbursementRepositoryInterface interface {
	Create(*model.Disbursement) error
	FindByDisbursementID(string) (*model.Disbursement, error)
	Update(*model.Disbursement) error
	UpdateWithVersion(*model.Disbursement, int) error
	DB() *gorm.DB
}

type IdempotencyRepositoryInterface interface {
	Create(*model.IdempotencyRecord) error
	FindByKey(string) (*model.IdempotencyRecord, error)
}

type AuditLogRepositoryInterface interface {
	Create(*model.AuditLog) error
	List(entityID *int, action *string, dateFrom *time.Time, dateTo *time.Time, page int, limit int) ([]model.AuditLog, int64, error)
}
