package model

import (
	"time"

	"gorm.io/gorm"
)

type Disbursement struct {
	gorm.Model

	DisbursementID string `gorm:"size:50;uniqueIndex;not null"`

	RecipientName string `gorm:"size:255;not null"`
	BankCode      string `gorm:"size:100;not null"`
	AccountNumber string `gorm:"size:100;not null"`

	Amount int64 `gorm:"not null"`

	AdminFee int64 `gorm:"not null"`

	Status string `gorm:"size:30;default:PENDING"`

	Version int `gorm:"default:1"`

	CreatedBy  string     `gorm:"size:100;not null"`
	ApprovedBy *string    `gorm:"size:100"`
	Note       *string    `gorm:"size:500"`
	DeletedAt  gorm.DeletedAt `gorm:"index"`

	// convenience timestamps from gorm.Model: CreatedAt, UpdatedAt
	// but expose CreatedAt as time.Time in DTO
	LastApprovedAt *time.Time
}