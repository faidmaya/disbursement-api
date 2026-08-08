package service

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"disbursement-platform/internal/dto"
	"disbursement-platform/internal/model"
	"gorm.io/gorm"
)

// fake repos
type fakeDisbursementRepo struct {
	findResp *model.Disbursement
	restoreErr error
	updateErr error
}

func (f *fakeDisbursementRepo) Create(d *model.Disbursement) error { return nil }
func (f *fakeDisbursementRepo) FindByDisbursementID(id string) (*model.Disbursement, error) {
	if f.findResp == nil { return nil, errors.New("not found") }
	return f.findResp, nil
}
func (f *fakeDisbursementRepo) Update(d *model.Disbursement) error { return f.updateErr }
func (f *fakeDisbursementRepo) UpdateWithVersion(d *model.Disbursement, v int) error { return f.updateErr }
func (f *fakeDisbursementRepo) DB() *gorm.DB { return nil }

type fakeIdempotencyRepo struct {
	rec *model.IdempotencyRecord
	err error
}
func (f *fakeIdempotencyRepo) Create(r *model.IdempotencyRecord) error { return nil }
func (f *fakeIdempotencyRepo) FindByKey(k string) (*model.IdempotencyRecord, error) { return f.rec, f.err }

type fakeAuditRepo struct{}
func (f *fakeAuditRepo) Create(a *model.AuditLog) error { return nil }
func (f *fakeAuditRepo) List(entityID *int, action *string, dateFrom *time.Time, dateTo *time.Time, page int, limit int) ([]model.AuditLog, int64, error) { return nil, 0, nil }

func TestApproveAlreadyFinalized(t *testing.T) {
	fdr := &fakeDisbursementRepo{findResp: &model.Disbursement{Status: "APPROVED"}}
	srv := NewDisbursementService(fdr, &fakeIdempotencyRepo{}, &fakeAuditRepo{})
	err := srv.ApproveDisbursement("DSB-1", dto.ApproveDisbursementRequest{Status: "APPROVED"}, "admin")
	if err == nil {
		t.Fatalf("expected error when approving already approved disbursement")
	}
}

func TestApproveOptimisticLock(t *testing.T) {
	fdr := &fakeDisbursementRepo{findResp: &model.Disbursement{Status: "PENDING", Version: 1}, updateErr: errors.New("optimistic lock failed")}
	srv := NewDisbursementService(fdr, &fakeIdempotencyRepo{}, &fakeAuditRepo{})
	err := srv.ApproveDisbursement("DSB-1", dto.ApproveDisbursementRequest{Status: "APPROVED"}, "admin")
	if err == nil || err.Error() != "concurrent modification: approval failed due to version conflict" {
		t.Fatalf("expected optimistic lock conflict error, got %v", err)
	}
}

func TestIdempotencyReplay(t *testing.T) {
	// prepare a cached response
	d := model.Disbursement{DisbursementID: "DISB-123", RecipientName: "Budi"}
	b, _ := json.Marshal(d)
	rec := &model.IdempotencyRecord{Model: gorm.Model{CreatedAt: time.Now()}, ResponseBody: b, ResponseCode: 201}
	idRepo := &fakeIdempotencyRepo{rec: rec, err: nil}
	srv := NewDisbursementService(&fakeDisbursementRepo{}, idRepo, &fakeAuditRepo{})
	res, replayed, record, err := srv.CreateDisbursement(dto.CreateDisbursementRequest{RecipientName: "Budi", BankCode: "BCA", AccountNumber: "123", Amount: 15000}, "key-1", "operator")
	if err != nil { t.Fatalf("unexpected error: %v", err) }
	if !replayed { t.Fatalf("expected replayed=true") }
	if record == nil { t.Fatalf("expected record to be returned") }
	if res.DisbursementID != "DISB-123" { t.Fatalf("unexpected id in replayed response") }
}
