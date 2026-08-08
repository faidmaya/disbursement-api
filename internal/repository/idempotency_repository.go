package repository

import (
	"disbursement-platform/internal/model"

	"gorm.io/gorm"
)

type IdempotencyRepository struct {
	db *gorm.DB
}

func NewIdempotencyRepository(db *gorm.DB) *IdempotencyRepository {
	return &IdempotencyRepository{
		db: db,
	}
}

func (r *IdempotencyRepository) FindByKey(key string) (*model.IdempotencyRecord, error) {

	var record model.IdempotencyRecord

	err := r.db.
		Where("idempotency_key = ?", key).
		First(&record).Error

	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (r *IdempotencyRepository) Create(record *model.IdempotencyRecord) error {
	return r.db.Create(record).Error
}