package repositories

import (
	"context"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	errWrap "order-service/common/error"
	errConstant "order-service/constants/error"
	"order-service/domain/dto"
	"order-service/domain/models"
)

type OrderHistoryRepository struct {
	db *gorm.DB
}

type IOrderHistoryRepository interface {
	Create(context.Context, *gorm.DB, *dto.OrderHistoryRequest) error
}

func NewOrderHistoryRepository(db *gorm.DB) IOrderHistoryRepository {
	return &OrderHistoryRepository{db: db}
}

func (o *OrderHistoryRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	param *dto.OrderHistoryRequest,
) error {
	orderHistory := &models.OrderHistory{
		OrderID: param.OrderID,
		Status:  param.Status,
	}

	db := tx
	if db == nil {
		db = o.db
	}
	err := db.
		WithContext(ctx).
		Create(orderHistory).
		Error
	if err != nil {
		logrus.Errorf("order history create query failed: %v", err)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}

	return nil
}
