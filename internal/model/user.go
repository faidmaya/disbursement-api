package model

import "gorm.io/gorm"

type User struct {
	gorm.Model

	Username string `gorm:"size:100;unique;not null"`
	Password string `gorm:"not null"`
	Role     string `gorm:"size:20;not null"`
}