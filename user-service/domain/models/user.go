package models

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID          uint      `gorm:"primaryKey;autoIncrement"`
	UUID        uuid.UUID `gorm:"type:uuid;not null;uniqueIndex"`
	Name        string    `gorm:"type:varchar(100);not null"`
	Username    string    `gorm:"type:varchar(20);not null;uniqueIndex"`
	Password    string    `gorm:"type:varchar(255);not null"`
	PhoneNumber string    `gorm:"type:varchar(15);not null"`
	Email       string    `gorm:"type:varchar(100);not null;uniqueIndex"`
	RoleID      uint      `gorm:"type:bigint;not null;index"`
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	Role        Role `gorm:"foreignKey:RoleID;references:ID;constraint:onUpdate:CASCADE,onDelete:RESTRICT"`
}
