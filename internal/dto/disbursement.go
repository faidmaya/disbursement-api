package dto

import "time"

type CreateDisbursementRequest struct {
	RecipientName string `json:"recipient_name" binding:"required"`
	BankCode      string `json:"bank_code" binding:"required"`
	AccountNumber string `json:"account_number" binding:"required"`
	Amount        int64  `json:"amount" binding:"required"`
	Note          string `json:"note"`
}

type ApproveDisbursementRequest struct {
	Status  string `json:"status" binding:"required"`
	Note    string `json:"note"`
}

type DisbursementResponse struct {
	DisbursementID  string    `json:"id"`
	RecipientName   string    `json:"recipient_name"`
	BankCode        string    `json:"bank_code"`
	AccountNumber   string    `json:"account_number"`
	Amount          int64     `json:"amount"`
	AdminFee        int64     `json:"admin_fee"`
	Status          string    `json:"status"`
	CreatedBy       string    `json:"created_by"`
	ApprovedBy      string    `json:"approved_by,omitempty"`
	Note            string    `json:"note,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}