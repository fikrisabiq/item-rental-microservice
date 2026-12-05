package repositories

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	errWrap "payment-service/common/error"
	"payment-service/constants"
	errConstant "payment-service/constants/error"
	errPayment "payment-service/constants/error/payment"
	"payment-service/domain/dto"
	"payment-service/domain/models"
)

var allowedPaymentSortColumns = map[string]string{
	"created_at": "created_at",
	"createdat":  "created_at",
	"updated_at": "updated_at",
	"updatedat":  "updated_at",
	"amount":     "amount",
	"status":     "status",
	"paid_at":    "paid_at",
	"paidat":     "paid_at",
	"expired_at": "expired_at",
	"expiredat":  "expired_at",
}

func buildPaymentSort(sortColumn, sortOrder *string) string {
	column := "created_at"
	order := "desc"

	if sortColumn != nil {
		if col, ok := allowedPaymentSortColumns[strings.ToLower(strings.TrimSpace(*sortColumn))]; ok {
			column = col
		}
	}
	if sortOrder != nil {
		if strings.EqualFold(strings.TrimSpace(*sortOrder), "asc") {
			order = "asc"
		}
	}
	return fmt.Sprintf("%s %s", column, order)
}

type PaymentRepository struct {
	db *gorm.DB
}

type IPaymentRepository interface {
	FindAllWithPagination(context.Context, *dto.PaymentRequestParam) ([]models.Payment, int64, error)
	FindByUUID(context.Context, string) (*models.Payment, error)
	FindByOrderID(context.Context, string) (*models.Payment, error)
	FindByOrderIDWithTx(context.Context, *gorm.DB, string) (*models.Payment, error)
	FindByOrderIDForUpdate(context.Context, *gorm.DB, string) (*models.Payment, error)
	Create(context.Context, *gorm.DB, *dto.PaymentRequest) (*models.Payment, error)
	Update(context.Context, *gorm.DB, string, *dto.UpdatePaymentRequest) (*models.Payment, error)
	MarkKafkaPublished(context.Context, string, constants.PaymentStatus) error
	DeleteInitialByOrderID(context.Context, string) error
}

func NewPaymentRepository(db *gorm.DB) IPaymentRepository {
	return &PaymentRepository{db: db}
}

func (p *PaymentRepository) FindAllWithPagination(
	ctx context.Context,
	param *dto.PaymentRequestParam,
) ([]models.Payment, int64, error) {
	var (
		fields []models.Payment
		total  int64
	)
	sort := buildPaymentSort(param.SortColumn, param.SortOrder)

	limit := param.Limit
	offset := (param.Page - 1) * limit
	err := p.db.
		WithContext(ctx).
		Limit(limit).
		Offset(offset).
		Order(sort).
		Find(&fields).
		Error
	if err != nil {
		logrus.Errorf("payment pagination query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	err = p.db.
		WithContext(ctx).
		Model(&models.Payment{}).
		Count(&total).
		Error
	if err != nil {
		logrus.Errorf("payment count query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return fields, total, nil
}

func (p *PaymentRepository) FindByUUID(ctx context.Context, id string) (*models.Payment, error) {
	var payment models.Payment
	err := p.db.
		WithContext(ctx).
		Where("uuid = ?", id).
		First(&payment).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errPayment.ErrPaymentNotFound
		}
		logrus.Errorf("payment find by uuid query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &payment, nil
}

func (p *PaymentRepository) FindByOrderID(ctx context.Context, orderID string) (*models.Payment, error) {
	return p.FindByOrderIDWithTx(ctx, p.db, orderID)
}

func (p *PaymentRepository) FindByOrderIDWithTx(ctx context.Context, tx *gorm.DB, orderID string) (*models.Payment, error) {
	db := tx
	if db == nil {
		db = p.db
	}
	var payment models.Payment
	err := db.
		WithContext(ctx).
		Where("order_id = ?", orderID).
		First(&payment).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errPayment.ErrPaymentNotFound
		}
		logrus.Errorf("payment find by order_id query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &payment, nil
}

func (p *PaymentRepository) FindByOrderIDForUpdate(ctx context.Context, tx *gorm.DB, orderID string) (*models.Payment, error) {
	db := tx
	if db == nil {
		db = p.db
	}
	var payment models.Payment
	err := db.
		WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ?", orderID).
		First(&payment).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errPayment.ErrPaymentNotFound
		}
		logrus.Errorf("payment find by order_id for update query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &payment, nil
}

func (p *PaymentRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	req *dto.PaymentRequest,
) (*models.Payment, error) {
	status := constants.Initial
	orderID, err := uuid.Parse(req.OrderID)
	if err != nil {
		return nil, errWrap.WrapError(errConstant.ErrInvalidUUID)
	}

	payment := models.Payment{
		UUID:        uuid.New(),
		OrderID:     orderID,
		UserID:      req.UserID,
		Amount:      req.Amount,
		PaymentLink: req.PaymentLink,
		ExpiredAt:   &req.ExpiredAt,
		Description: req.Description,
		Status:      &status,
	}

	db := tx
	if db == nil {
		db = p.db
	}
	err = db.WithContext(ctx).Create(&payment).Error
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errPayment.ErrPaymentAlreadyExists
		}
		logrus.Errorf("payment create query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &payment, nil
}

func (p *PaymentRepository) Update(
	ctx context.Context,
	tx *gorm.DB,
	orderID string,
	req *dto.UpdatePaymentRequest,
) (*models.Payment, error) {
	db := tx
	if db == nil {
		db = p.db
	}
	payment := models.Payment{
		Status:        req.Status,
		TransactionID: req.TransactionID,
		InvoiceLink:   req.InvoiceLink,
		PaidAt:        req.PaidAt,
		VANumber:      req.VANumber,
		Bank:          req.Bank,
		Acquirer:      req.Acquirer,
	}
	if req.PaymentLink != nil {
		payment.PaymentLink = *req.PaymentLink
	}

	result := db.WithContext(ctx).Model(&models.Payment{}).Where("order_id = ?", orderID).Updates(&payment)
	if result.Error != nil {
		logrus.Errorf("payment update query failed for order %s: %v", orderID, result.Error)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	if result.RowsAffected == 0 {
		return nil, errPayment.ErrPaymentNotFound
	}
	return &payment, nil
}

func (p *PaymentRepository) MarkKafkaPublished(
	ctx context.Context,
	orderID string,
	status constants.PaymentStatus,
) error {
	result := p.db.
		WithContext(ctx).
		Model(&models.Payment{}).
		Where("order_id = ? AND status = ?", orderID, status).
		Update("kafka_published_status", status)
	if result.Error != nil {
		logrus.Errorf("payment mark kafka published query failed for order %s: %v", orderID, result.Error)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}
	return nil
}

func (p *PaymentRepository) DeleteInitialByOrderID(ctx context.Context, orderID string) error {
	result := p.db.
		WithContext(ctx).
		Where("order_id = ? AND status = ? AND payment_link = ''", orderID, constants.Initial).
		Delete(&models.Payment{})
	if result.Error != nil {
		logrus.Errorf("payment delete initial reservation failed for order %s: %v", orderID, result.Error)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}
	return nil
}
