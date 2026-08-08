package repository

import (
	"fmt"
	"time"

	"disbursement-platform/internal/model"

	"gorm.io/gorm"
)

type DisbursementRepository struct {
	db *gorm.DB
}

func NewDisbursementRepository(db *gorm.DB) *DisbursementRepository {
	return &DisbursementRepository{
		db: db,
	}
}

func (r *DisbursementRepository) Create(disbursement *model.Disbursement) error {
	return r.db.Create(disbursement).Error
}

func (r *DisbursementRepository) FindByID(id uint) (*model.Disbursement, error) {

	var disbursement model.Disbursement

	err := r.db.First(&disbursement, id).Error
	if err != nil {
		return nil, err
	}

	return &disbursement, nil
}

func (r *DisbursementRepository) Update(
	disbursement *model.Disbursement,
) error {

	return r.db.Save(disbursement).Error
}

func (r *DisbursementRepository) UpdateWithVersion(
	disbursement *model.Disbursement,
	expectedVersion int,
) error {

	updates := map[string]interface{}{
		"status":  disbursement.Status,
		"version": disbursement.Version,
		"updated_at": time.Now(),
	}
	if disbursement.ApprovedBy != nil {
		updates["approved_by"] = *disbursement.ApprovedBy
	}
	if disbursement.Note != nil {
		updates["note"] = *disbursement.Note
	}

	result := r.db.Model(&model.Disbursement{}).
		Where("id = ? AND version = ?", disbursement.ID, expectedVersion).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("optimistic lock failed")
	}

	return nil
}

func (r *DisbursementRepository) FindByDisbursementID(id string) (*model.Disbursement, error) {

	var disbursement model.Disbursement

	err := r.db.
		Where("disbursement_id = ?", id).
		First(&disbursement).Error

	if err != nil {
		return nil, err
	}

	return &disbursement, nil
}

func (r *DisbursementRepository) DB() *gorm.DB {
	return r.db
}
