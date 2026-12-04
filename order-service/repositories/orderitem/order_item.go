package repositories

import (
	"context"
	errWrap "order-service/common/error"
	errConstant "order-service/constants/error"
	"order-service/domain/models"

	"gorm.io/gorm"
)

type OrderItemRepository struct {
	db *gorm.DB
}

type IOrderItemRepository interface {
	FindByOrderID(context.Context, uint) ([]models.OrderItem, error)
	Create(context.Context, *gorm.DB, []models.OrderItem) error
}

func NewOrderItemRepository(db *gorm.DB) IOrderItemRepository {
	return &OrderItemRepository{db: db}
}

func (o *OrderItemRepository) FindByOrderID(
	ctx context.Context,
	orderID uint,
) ([]models.OrderItem, error) {
	var orderItems []models.OrderItem
	err := o.db.
		WithContext(ctx).
		Where("order_id = ?", orderID).
		Find(&orderItems).
		Error
	if err != nil {
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return orderItems, nil
}

func (o *OrderItemRepository) Create(ctx context.Context, tx *gorm.DB, request []models.OrderItem) error {
	err := tx.
		WithContext(ctx).
		Create(&request).
		Error
	if err != nil {
		return errWrap.WrapError(errConstant.ErrSQLError)
	}

	return nil
}
