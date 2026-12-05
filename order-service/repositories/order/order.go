package repositories

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	errWrap "order-service/common/error"
	errConstant "order-service/constants/error"
	errOrder "order-service/constants/error/order"
	"order-service/domain/dto"
	"order-service/domain/models"
	"strconv"
	"strings"
	"time"
)

var allowedOrderSortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"code":       "code",
	"amount":     "amount",
	"status":     "status",
	"date":       "date",
	"is_paid":    "is_paid",
}

func buildOrderSort(sortColumn, sortOrder *string) string {
	column := "created_at"
	order := "desc"

	if sortColumn != nil {
		if allowed, ok := allowedOrderSortColumns[strings.ToLower(strings.TrimSpace(*sortColumn))]; ok {
			column = allowed
		}
	}

	if sortOrder != nil {
		normalized := strings.ToLower(strings.TrimSpace(*sortOrder))
		if normalized == "asc" || normalized == "desc" {
			order = normalized
		}
	}

	return fmt.Sprintf("%s %s", column, order)
}

type OrderRepository struct {
	db *gorm.DB
}

type IOrderRepository interface {
	FindAllWithPagination(context.Context, *dto.OrderRequestParam, string) ([]models.Order, int64, error)
	FindByUserID(context.Context, string) ([]models.Order, error)
	FindByUUID(context.Context, string) (*models.Order, error)
	FindByUUIDWithTx(context.Context, *gorm.DB, string) (*models.Order, error)
	FindByUUIDForUpdate(context.Context, *gorm.DB, string) (*models.Order, error)
	Create(context.Context, *gorm.DB, *models.Order) (*models.Order, error)
	Update(context.Context, *gorm.DB, *models.Order, uuid.UUID) error
	UpdateFields(context.Context, *gorm.DB, map[string]any, uuid.UUID) error
}

func NewOrderRepository(db *gorm.DB) IOrderRepository {
	return &OrderRepository{db: db}
}

func (o *OrderRepository) FindAllWithPagination(
	ctx context.Context,
	param *dto.OrderRequestParam,
	userID string,
) ([]models.Order, int64, error) {
	var (
		orders []models.Order
		total  int64
	)
	sort := buildOrderSort(param.SortColumn, param.SortOrder)

	limit := param.Limit
	offset := (param.Page - 1) * limit

	query := o.db.WithContext(ctx).Model(&models.Order{})
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}

	err := query.
		Limit(limit).
		Offset(offset).
		Order(sort).
		Find(&orders).
		Error
	if err != nil {
		logrus.Errorf("order pagination query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	countQuery := o.db.WithContext(ctx).Model(&models.Order{})
	if userID != "" {
		countQuery = countQuery.Where("user_id = ?", userID)
	}
	err = countQuery.Count(&total).Error
	if err != nil {
		logrus.Errorf("order count query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return orders, total, nil
}

func (o *OrderRepository) FindByUUID(ctx context.Context, id string) (*models.Order, error) {
	return o.FindByUUIDWithTx(ctx, o.db, id)
}

func (o *OrderRepository) FindByUUIDWithTx(ctx context.Context, tx *gorm.DB, id string) (*models.Order, error) {
	db := tx
	if db == nil {
		db = o.db
	}
	var order models.Order
	err := db.
		WithContext(ctx).
		Where("uuid = ?", id).
		First(&order).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errWrap.WrapError(errOrder.ErrOrderNotFound)
		}
		logrus.Errorf("order find by uuid query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return &order, nil
}

func (o *OrderRepository) FindByUUIDForUpdate(ctx context.Context, tx *gorm.DB, id string) (*models.Order, error) {
	db := tx
	if db == nil {
		db = o.db
	}
	var order models.Order
	err := db.
		WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("uuid = ?", id).
		First(&order).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errWrap.WrapError(errOrder.ErrOrderNotFound)
		}
		logrus.Errorf("order find by uuid for update query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return &order, nil
}

func (o *OrderRepository) FindByUserID(ctx context.Context, userID string) ([]models.Order, error) {
	var orders []models.Order
	err := o.db.
		WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at desc").
		Limit(200).
		Find(&orders).
		Error
	if err != nil {
		logrus.Errorf("order find by user_id query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return orders, nil
}

const orderCodeAdvisoryLockKey int64 = 982451653

func (o *OrderRepository) incrementCode(ctx context.Context, tx *gorm.DB) (*string, error) {
	db := tx
	if db == nil {
		db = o.db
	}
	if err := db.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(?)", orderCodeAdvisoryLockKey).Error; err != nil {
		logrus.Errorf("order advisory lock query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	var (
		order  models.Order
		result string
		today  = time.Now().Format("20060102")
	)
	err := db.WithContext(ctx).Order("id desc").First(&order).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logrus.Errorf("order latest code query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	nextNumber := 1
	if order.ID != 0 {
		parts := strings.Split(order.Code, "-")
		if len(parts) >= 2 {
			if parsed, convErr := strconv.Atoi(parts[1]); convErr == nil && parsed > 0 {
				nextNumber = parsed + 1
			}
		}
	}
	result = fmt.Sprintf("ORD-%05d-%s", nextNumber, today)

	return &result, nil
}

func (o *OrderRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	param *models.Order,
) (*models.Order, error) {
	code, err := o.incrementCode(ctx, tx)
	if err != nil {
		return nil, err
	}

	orderUUID := param.UUID
	if orderUUID == uuid.Nil {
		orderUUID = uuid.New()
	}

	order := &models.Order{
		UUID:   orderUUID,
		Code:   *code,
		UserID: param.UserID,
		Amount: param.Amount,
		Date:   param.Date,
		Status: param.Status,
		IsPaid: param.IsPaid,
	}

	err = tx.
		WithContext(ctx).
		Create(order).
		Error
	if err != nil {
		logrus.Errorf("order create query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return order, nil
}

func (o *OrderRepository) Update(
	ctx context.Context,
	tx *gorm.DB,
	request *models.Order,
	orderUUID uuid.UUID,
) error {
	result := tx.
		WithContext(ctx).
		Model(&models.Order{}).
		Where("uuid = ?", orderUUID).
		Updates(request)
	if result.Error != nil {
		logrus.Errorf("order update query failed for uuid %s: %v", orderUUID, result.Error)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}
	if result.RowsAffected == 0 {
		return errWrap.WrapError(errOrder.ErrOrderNotFound)
	}
	return nil
}

func (o *OrderRepository) UpdateFields(
	ctx context.Context,
	tx *gorm.DB,
	fields map[string]any,
	orderUUID uuid.UUID,
) error {
	db := tx
	if db == nil {
		db = o.db
	}
	result := db.
		WithContext(ctx).
		Model(&models.Order{}).
		Where("uuid = ?", orderUUID).
		Updates(fields)
	if result.Error != nil {
		logrus.Errorf("order update fields query failed for uuid %s: %v", orderUUID, result.Error)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}
	if result.RowsAffected == 0 {
		return errWrap.WrapError(errOrder.ErrOrderNotFound)
	}
	return nil
}
