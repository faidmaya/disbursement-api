package model

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type IdempotencyRecord struct {
	gorm.Model

	IdempotencyKey string         `gorm:"size:255;uniqueIndex;not null"`

	RequestHash     string         `gorm:"size:64;not null"`
	ResponseCode    int
	ResponseBody    datatypes.JSON
	ResponseCreated time.Time      `gorm:"autoCreateTime"`
}