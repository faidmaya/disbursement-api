package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"disbursement-platform/internal/dto"
	"disbursement-platform/internal/logger"
	"disbursement-platform/internal/model"
	"disbursement-platform/internal/repository"

	"gorm.io/gorm"
)

// rest of file unchanged...

type DisbursementService struct {
	disbursementRepo repository.DisbursementRepositoryInterface
	idempotencyRepo  repository.IdempotencyRepositoryInterface
	auditLogRepo     repository.AuditLogRepositoryInterface
}

func NewDisbursementService(
	disbursementRepo repository.DisbursementRepositoryInterface,
	idempotencyRepo repository.IdempotencyRepositoryInterface,
	auditLogRepo repository.AuditLogRepositoryInterface,
) *DisbursementService {

	return &DisbursementService{
		disbursementRepo: disbursementRepo,
		idempotencyRepo:  idempotencyRepo,
		auditLogRepo:     auditLogRepo,
	}
}

func generateDisbursementID() string {
	return fmt.Sprintf("DISB-%d", time.Now().UnixNano())
}

// calculateAdminFee encapsulates fee logic for unit tests
func calculateAdminFee(amount int64) int64 {
	if amount >= 5000000 {
		return 5000
	}
	return 2500
}

// CreateDisbursement supports idempotency: if an idempotency record exists and is still within 24h,
// returns the cached response (replayed=true). Otherwise creates the disbursement and stores idempotency record.
func (s *DisbursementService) CreateDisbursement(
	req dto.CreateDisbursementRequest,
	idempotencyKey string,
	createdBy string,
) (*model.Disbursement, bool, *model.IdempotencyRecord, error) {

	if idempotencyKey != "" {
		record, err := s.idempotencyRepo.FindByKey(idempotencyKey)
		if err == nil {
			// check expiry (24 hours)
			if time.Since(record.CreatedAt) <= 24*time.Hour {
				// replay: unmarshal response body into model and return
				var cached model.Disbursement
				_ = json.Unmarshal(record.ResponseBody, &cached)
				return &cached, true, record, nil
			}
			// expired: continue to create and will overwrite / create new record
		}
	}

	// validation
	if req.Amount < 10000 {
		return nil, false, nil, errors.New("amount must be at least 10000")
	}
	if req.Amount <= 0 {
		return nil, false, nil, errors.New("amount must be positive")
	}

	disbursement := model.Disbursement{
		DisbursementID: generateDisbursementID(),

		RecipientName: req.RecipientName,
		BankCode:      req.BankCode,
		AccountNumber: req.AccountNumber,

		Amount: req.Amount,

		AdminFee: calculateAdminFee(req.Amount),

		Status:    "PENDING",
		CreatedBy: createdBy,
		Note:      nil,
	}

	err := s.disbursementRepo.DB().Transaction(func(tx *gorm.DB) error {

		// simpan disbursement
		if err := tx.Create(&disbursement).Error; err != nil {
			return err
		}

		// create idempotency record if key provided
		if idempotencyKey != "" {
			// build response payload as the API returns it (to ensure identical replay)
			respMap := map[string]interface{}{
				"success": true,
				"data": map[string]interface{}{
					"id":             disbursement.DisbursementID,
					"recipient_name":  disbursement.RecipientName,
					"bank_code":       disbursement.BankCode,
					"account_number":  disbursement.AccountNumber,
					"amount":          disbursement.Amount,
					"admin_fee":       disbursement.AdminFee,
					"status":          disbursement.Status,
					"created_by":      disbursement.CreatedBy,
					"created_at":      disbursement.CreatedAt,
					"updated_at":      disbursement.UpdatedAt,
				},
			}
			b, err := json.Marshal(respMap)
			if err != nil {
				return err
			}

			record := model.IdempotencyRecord{
				IdempotencyKey: idempotencyKey,
				RequestHash:    "-",
				ResponseCode:   201,
				ResponseBody:   b,
			}

			if err := tx.Create(&record).Error; err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
    // Jika error karena duplikat idempotency key, lakukan replay
    if idempotencyKey != "" && (strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint")) {
        record, lookupErr := s.idempotencyRepo.FindByKey(idempotencyKey)
        if lookupErr == nil && record != nil && time.Since(record.CreatedAt) <= 24*time.Hour {
            var cached model.Disbursement
            _ = json.Unmarshal(record.ResponseBody, &cached)
            return &cached, true, record, nil
        }
    }
    return nil, false, nil, err
}

	// write audit log asynchronously; do not block main operation
	go func(d model.Disbursement) {
		afterData, _ := json.Marshal(d)
		auditLog := model.AuditLog{
			EntityID:   d.ID,
			EntityType: "DISBURSEMENT",
			Action:     "CREATE",
			Actor:      createdBy,
			AfterData:  afterData,
		}
		if err := s.auditLogRepo.Create(&auditLog); err != nil {
			// best-effort: log failure, do not rollback
			logger.Error("audit_write_failed", map[string]interface{}{"error": err.Error(), "action": "create"})
		}
	}(disbursement)

	return &disbursement, false, nil, nil
}

func (s *DisbursementService) ApproveDisbursement(
	disbursementID string,
	req dto.ApproveDisbursementRequest,
	username string,
) error {

	// validate status
	reqStatus := strings.ToUpper(req.Status)
	if reqStatus != "APPROVED" && reqStatus != "REJECTED" {
		return errors.New("status must be APPROVED or REJECTED")
	}

	disbursement, err := s.disbursementRepo.FindByDisbursementID(disbursementID)
	if err != nil {
		return err
	}

	// cannot change if already final
	if disbursement.Status == "APPROVED" || disbursement.Status == "REJECTED" {
		return errors.New("disbursement already finalized; status cannot be changed")
	}

	// apply update
	disbursement.Status = reqStatus
	if req.Note != "" {
		disbursement.Note = &req.Note
	}
	now := time.Now()
	disbursement.LastApprovedAt = &now
	approvedBy := username
	disbursement.ApprovedBy = &approvedBy
	oldVersion := disbursement.Version
	disbursement.Version = disbursement.Version + 1

	err = s.disbursementRepo.UpdateWithVersion(
		disbursement,
		oldVersion,
	)
	if err != nil {
		// optimistic lock failed
		if err.Error() == "optimistic lock failed" {
			return errors.New("version conflict: concurrent modification, approval failed")
		}
		return err
	}

	// write audit log asynchronously
	go func(d model.Disbursement, actor string) {
		afterData, _ := json.Marshal(d)
		auditLog := model.AuditLog{
			EntityID:   d.ID,
			EntityType: "DISBURSEMENT",
			Action:     "STATUS_CHANGED",
			Actor:      actor,
			AfterData:  afterData,
		}
		if err := s.auditLogRepo.Create(&auditLog); err != nil {
			logger.Error("audit_write_failed", map[string]interface{}{"error": err.Error(), "action": "status_changed"})
		}
	}(*disbursement, username)

	return nil
}

func (s *DisbursementService) DeleteDisbursement(id string) error {
	disbursement, err := s.disbursementRepo.FindByDisbursementID(id)
	if err != nil {
		return err
	}

	if disbursement.Status != "PENDING" {
		return errors.New("only PENDING disbursement can be deleted")
	}

	// soft delete
	if err := s.disbursementRepo.DB().Delete(&model.Disbursement{}, disbursement.ID).Error; err != nil {
		return err
	}

	// audit (async)
	go func(d model.Disbursement) {
		beforeData, _ := json.Marshal(d)
		auditLog := model.AuditLog{
			EntityID:   d.ID,
			EntityType: "DISBURSEMENT",
			Action:     "DELETE",
			Actor:      d.CreatedBy,
			BeforeData: beforeData,
		}
		if err := s.auditLogRepo.Create(&auditLog); err != nil {
			logger.Error("audit_write_failed", map[string]interface{}{"error": err.Error(), "action": "delete"})
		}
	}(*disbursement)

	return nil
}

// ListDisbursements returns filtered & paginated disbursements and total count
func (s *DisbursementService) ListDisbursements(
	page, limit int,
	search, status, dateFrom, dateTo, sortBy, sortOrder string,
) ([]model.Disbursement, int64, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	off := (page - 1) * limit

	db := s.disbursementRepo.DB().Model(&model.Disbursement{})

	if search != "" {
		db = db.Where("recipient_name ILIKE ?", "%"+search+"%")
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if dateFrom != "" {
		db = db.Where("created_at >= ?", dateFrom)
	}
	if dateTo != "" {
		db = db.Where("created_at <= ?", dateTo)
	}

	if sortBy == "amount" {
		sortBy = "amount"
	} else {
		sortBy = "created_at"
	}
	if sortOrder != "asc" {
		sortOrder = "desc"
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []model.Disbursement
	if err := db.Order(sortBy + " " + sortOrder).Offset(off).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (s *DisbursementService) GetByDisbursementID(id string) (*model.Disbursement, error) {
	return s.disbursementRepo.FindByDisbursementID(id)
}
