package models

import (
	"order-service/constants"
	"time"
)

type OrderHistory struct {
	ID        uint                        `gorm:"primaryKey;autoIncrement"`
	OrderID   uint                        `gorm:"type:bigint;not null;index"`
	Status    constants.OrderStatusString `gorm:"type:varchar(30);not null"`
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Order     Order `gorm:"foreignKey:OrderID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
}
