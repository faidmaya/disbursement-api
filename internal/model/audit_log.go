package model

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type AuditLog struct {
	gorm.Model

	EntityID   uint           `gorm:"not null"`
	EntityType string         `gorm:"size:50;not null"`

	Action string `gorm:"size:100;not null"`

	Actor string `gorm:"size:100;not null"`

	BeforeData datatypes.JSON
	AfterData  datatypes.JSON
}