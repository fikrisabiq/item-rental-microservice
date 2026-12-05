package models

import (
	"github.com/google/uuid"
	"order-service/constants"
	"time"
)

type Order struct {
	ID        uint                  `gorm:"primaryKey;autoIncrement"`
	UUID      uuid.UUID             `gorm:"type:uuid;not null;uniqueIndex"`
	Code      string                `gorm:"type:varchar(30);not null;uniqueIndex"`
	UserID    uuid.UUID             `gorm:"type:uuid;not null;index"`
	PaymentID uuid.UUID             `gorm:"type:uuid;not null;index"`
	Amount    float64               `gorm:"type:decimal(15,2);not null"`
	Status        constants.OrderStatus `gorm:"type:int;not null"`
	Date          time.Time             `gorm:"type:timestamptz;not null"`
	IsPaid        bool                  `gorm:"type:boolean;not null"`
	StockRestored bool                  `gorm:"type:boolean;not null;default:false"`
	PaidAt        *time.Time            `gorm:"type:timestamptz"`
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
}
