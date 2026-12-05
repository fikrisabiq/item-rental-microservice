package repositories

import (
	"context"
	errWrap "order-service/common/error"
	errConstant "order-service/constants/error"
	"order-service/domain/models"

	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type OrderItemRepository struct {
	db *gorm.DB
}

type IOrderItemRepository interface {
	FindByOrderID(context.Context, uint) ([]models.OrderItem, error)
	FindByOrderIDWithTx(context.Context, *gorm.DB, uint) ([]models.OrderItem, error)
	Create(context.Context, *gorm.DB, []models.OrderItem) error
}

func NewOrderItemRepository(db *gorm.DB) IOrderItemRepository {
	return &OrderItemRepository{db: db}
}

func (o *OrderItemRepository) FindByOrderID(
	ctx context.Context,
	orderID uint,
) ([]models.OrderItem, error) {
	return o.FindByOrderIDWithTx(ctx, o.db, orderID)
}

func (o *OrderItemRepository) FindByOrderIDWithTx(
	ctx context.Context,
	tx *gorm.DB,
	orderID uint,
) ([]models.OrderItem, error) {
	db := tx
	if db == nil {
		db = o.db
	}
	var orderItems []models.OrderItem
	err := db.
		WithContext(ctx).
		Where("order_id = ?", orderID).
		Find(&orderItems).
		Error
	if err != nil {
		logrus.Errorf("order items find by order_id query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return orderItems, nil
}

func (o *OrderItemRepository) Create(ctx context.Context, tx *gorm.DB, request []models.OrderItem) error {
	db := tx
	if db == nil {
		db = o.db
	}
	err := db.
		WithContext(ctx).
		Create(&request).
		Error
	if err != nil {
		logrus.Errorf("order items create query failed: %v", err)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}

	return nil
}
