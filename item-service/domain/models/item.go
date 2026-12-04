package models

import (
	"item-service/constants"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

type Item struct {
	ID          uint                 `gorm:"primaryKey;autoIncrement"`
	UUID        uuid.UUID            `gorm:"type:uuid;not null;uniqueIndex"`
	CategoryID  uint                 `gorm:"type:bigint;not null;index"`
	Code        string               `gorm:"type:varchar(20);not null;uniqueIndex:idx_items_code_active,where:deleted_at IS NULL"`
	Name        string               `gorm:"type:varchar(100);not null"`
	Description string               `gorm:"type:text"`
	PricePerDay int                  `gorm:"type:int;not null"`
	Stock       int                  `gorm:"type:int;not null;default:0"`
	Status      constants.ItemStatus `gorm:"type:int;not null;default:100"`
	Images      pq.StringArray       `gorm:"type:text[];not null"`
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	DeletedAt   gorm.DeletedAt `gorm:"index"`
	Category    Category       `gorm:"foreignKey:CategoryID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
}

func (Item) TableName() string {
	return "items"
}
