package models

import "time"

type StockAdjustmentLog struct {
	ID             uint      `gorm:"primaryKey;autoIncrement"`
	IdempotencyKey string    `gorm:"type:varchar(128);not null;uniqueIndex"`
	Action         string    `gorm:"type:varchar(20);not null"`
	PayloadHash    string    `gorm:"type:varchar(64);not null;default:''"`
	CreatedAt      time.Time
}
