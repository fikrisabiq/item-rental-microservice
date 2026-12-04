package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Category struct {
	ID          uint           `gorm:"primaryKey;autoIncrement"`
	UUID        uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex"`
	Code        string         `gorm:"type:varchar(20);not null;uniqueIndex:idx_categories_code_active,where:deleted_at IS NULL"`
	Name        string         `gorm:"type:varchar(100);not null"`
	Description string         `gorm:"type:text"`
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	DeletedAt   gorm.DeletedAt `gorm:"index"`
	Items       []Item         `gorm:"foreignKey:CategoryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
}

func (Category) TableName() string {
	return "categories"
}
