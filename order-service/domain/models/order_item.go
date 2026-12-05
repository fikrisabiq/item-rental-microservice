package models

import (
	"time"

	"github.com/google/uuid"
)

type OrderItem struct {
	ID        uint      `gorm:"primaryKey;autoIncrement"`
	OrderID   uint      `gorm:"type:bigint;not null;index"`
	ItemID    uuid.UUID `gorm:"type:uuid;not null;index"`
	Quantity  int       `gorm:"type:int;not null;default:1"`
	Price     float64   `gorm:"type:decimal(15,2);not null"`
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Order     Order `gorm:"foreignKey:OrderID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
}

func (OrderItem) TableName() string {
	return "order_items"
}
