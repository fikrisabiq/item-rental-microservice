package repositories

import (
	"context"
	"errors"
	"fmt"
	errWrap "item-service/common/error"
	"item-service/constants"
	errConstant "item-service/constants/error"
	errItem "item-service/constants/error/item"
	"item-service/domain/dto"
	"item-service/domain/models"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ItemRepository struct {
	db *gorm.DB
}

type IItemRepository interface {
	FindAllWithPagination(context.Context, *dto.ItemRequestParam, *uint) ([]models.Item, int64, error)
	FindAllWithoutPagination(context.Context, *uint) ([]models.Item, error)
	FindByUUID(context.Context, string) (*models.Item, error)
	FindByCode(context.Context, string) (*models.Item, error)
	Create(context.Context, *models.Item) (*models.Item, error)
	Update(context.Context, string, *models.Item, *int, *constants.ItemStatus) (*models.Item, error)
	UpdateStatusBatch(context.Context, constants.ItemStatus, []string) error
	AdjustStockBatch(context.Context, string, string, map[string]int) error
	Delete(context.Context, string) error
}

var allowedItemSortColumns = map[string]string{
	"created_at":    "created_at",
	"updated_at":    "updated_at",
	"name":          "name",
	"code":          "code",
	"price_per_day": "price_per_day",
	"stock":         "stock",
	"status":        "status",
}

func NewItemRepository(db *gorm.DB) IItemRepository {
	return &ItemRepository{db: db}
}

func buildItemSort(sortColumn, sortOrder *string) string {
	column := "created_at"
	order := "desc"

	if sortColumn != nil {
		if allowed, ok := allowedItemSortColumns[strings.ToLower(strings.TrimSpace(*sortColumn))]; ok {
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

func (i *ItemRepository) FindAllWithPagination(
	ctx context.Context,
	param *dto.ItemRequestParam,
	categoryID *uint,
) ([]models.Item, int64, error) {
	var (
		items []models.Item
		total int64
	)

	sort := buildItemSort(param.SortColumn, param.SortOrder)
	limit := param.Limit
	offset := (param.Page - 1) * limit

	query := i.db.WithContext(ctx).Model(&models.Item{})
	if categoryID != nil {
		query = query.Where("category_id = ?", *categoryID)
	}
	if param.Search != nil && strings.TrimSpace(*param.Search) != "" {
		searchPattern := "%" + strings.ToLower(strings.TrimSpace(*param.Search)) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(code) LIKE ?", searchPattern, searchPattern)
	}

	if err := query.Count(&total).Error; err != nil {
		logrus.Errorf("item count query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	err := query.
		Preload("Category").
		Limit(limit).
		Offset(offset).
		Order(sort).
		Find(&items).
		Error
	if err != nil {
		logrus.Errorf("item pagination query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return items, total, nil
}

func (i *ItemRepository) FindAllWithoutPagination(ctx context.Context, categoryID *uint) ([]models.Item, error) {
	var items []models.Item
	query := i.db.WithContext(ctx).Preload("Category")
	if categoryID != nil {
		query = query.Where("category_id = ?", *categoryID)
	}

	err := query.Order("created_at desc").Find(&items).Error
	if err != nil {
		logrus.Errorf("item list query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return items, nil
}

func (i *ItemRepository) FindByUUID(ctx context.Context, itemUUID string) (*models.Item, error) {
	var item models.Item
	err := i.db.
		WithContext(ctx).
		Preload("Category").
		Where("uuid = ?", itemUUID).
		First(&item).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errWrap.WrapError(errItem.ErrItemNotFound)
		}
		logrus.Errorf("item find by uuid query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &item, nil
}

func (i *ItemRepository) FindByCode(ctx context.Context, code string) (*models.Item, error) {
	var item models.Item
	err := i.db.
		WithContext(ctx).
		Where("code = ?", code).
		First(&item).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		logrus.Errorf("item find by code query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &item, nil
}

func (i *ItemRepository) Create(ctx context.Context, req *models.Item) (*models.Item, error) {
	status := req.Status
	if status == 0 {
		status = constants.Available
	}

	item := models.Item{
		UUID:        uuid.New(),
		CategoryID:  req.CategoryID,
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		PricePerDay: req.PricePerDay,
		Stock:       req.Stock,
		Status:      status,
		Images:      req.Images,
	}

	if err := i.db.WithContext(ctx).Create(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errItem.ErrItemCodeExists
		}
		logrus.Errorf("item create query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return i.FindByUUID(ctx, item.UUID.String())
}

func (i *ItemRepository) Update(
	ctx context.Context,
	itemUUID string,
	req *models.Item,
	stock *int,
	explicitStatus *constants.ItemStatus,
) (*models.Item, error) {
	err := i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.Item
		if txErr := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("uuid = ?", itemUUID).
			First(&existing).Error; txErr != nil {
			if errors.Is(txErr, gorm.ErrRecordNotFound) {
				return errWrap.WrapError(errItem.ErrItemNotFound)
			}
			logrus.Errorf("item lock for update failed for uuid %s: %v", itemUUID, txErr)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}

		effectiveStock := existing.Stock
		if stock != nil {
			effectiveStock = *stock
		}

		effectiveStatus := existing.Status
		if explicitStatus != nil {
			effectiveStatus = *explicitStatus
		}
		if effectiveStatus == constants.Available && effectiveStock == 0 && stock != nil {
			effectiveStatus = constants.Rented
		} else if explicitStatus == nil && effectiveStatus == constants.Rented && effectiveStock > 0 {
			effectiveStatus = constants.Available
		}

		updates := map[string]any{
			"category_id":   req.CategoryID,
			"code":          req.Code,
			"name":          req.Name,
			"description":   req.Description,
			"price_per_day": req.PricePerDay,
			"stock":         effectiveStock,
			"status":        effectiveStatus,
			"images":        req.Images,
		}

		result := tx.Model(&models.Item{}).Where("id = ?", existing.ID).Updates(updates)
		if result.Error != nil {
			if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
				return errItem.ErrItemCodeExists
			}
			logrus.Errorf("item update query failed for uuid %s: %v", itemUUID, result.Error)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return i.FindByUUID(ctx, itemUUID)
}

func (i *ItemRepository) UpdateStatusBatch(
	ctx context.Context,
	status constants.ItemStatus,
	itemUUIDs []string,
) error {
	return i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.Item{}).Where("uuid IN ?", itemUUIDs).Count(&count).Error; err != nil {
			logrus.Errorf("item status batch count query failed: %v", err)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}
		if count != int64(len(itemUUIDs)) {
			return errWrap.WrapError(errItem.ErrItemNotFound)
		}

		if err := tx.Model(&models.Item{}).Where("uuid IN ?", itemUUIDs).Update("status", status).Error; err != nil {
			logrus.Errorf("item status batch update query failed: %v", err)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}
		return nil
	})
}

func (i *ItemRepository) AdjustStockBatch(
	ctx context.Context,
	idempotencyKey string,
	action string,
	quantities map[string]int,
) error {
	itemUUIDs := make([]string, 0, len(quantities))
	for id := range quantities {
		itemUUIDs = append(itemUUIDs, id)
	}

	return i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if idempotencyKey != "" {
			res := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "idempotency_key"}},
				DoNothing: true,
			}).Create(&models.StockAdjustmentLog{
				IdempotencyKey: idempotencyKey,
				Action:         action,
			})
			if res.Error != nil {
				logrus.Errorf("stock adjustment idempotency insert failed: %v", res.Error)
				return errWrap.WrapError(errConstant.ErrSQLError)
			}
			if res.RowsAffected == 0 {
				return nil
			}
		}

		var items []models.Item
		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("uuid IN ?", itemUUIDs).
			Order("id asc").
			Find(&items).Error; err != nil {
			logrus.Errorf("item adjust stock lock query failed: %v", err)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}
		if len(items) != len(itemUUIDs) {
			return errWrap.WrapError(errItem.ErrItemNotFound)
		}

		for _, item := range items {
			qty := quantities[item.UUID.String()]
			if qty <= 0 || qty > math.MaxInt32 {
				return errWrap.WrapError(errItem.ErrItemInvalidQuantity)
			}

			newStock := item.Stock
			newStatus := item.Status

			switch action {
			case "deduct":
				if item.Status != constants.Available {
					return errWrap.WrapError(errItem.ErrItemNotAvailable)
				}
				if item.Stock < qty {
					return errWrap.WrapError(errItem.ErrItemInsufficientStock)
				}
				newStock = item.Stock - qty
				if newStock == 0 {
					newStatus = constants.Rented
				}
			case "restore":
				if qty > math.MaxInt32-item.Stock {
					return errWrap.WrapError(errItem.ErrItemInvalidQuantity)
				}
				newStock = item.Stock + qty
				if item.Status == constants.Rented && newStock > 0 {
					newStatus = constants.Available
				}
			default:
				return errWrap.WrapError(errItem.ErrItemInvalidStatus)
			}

			if err := tx.Model(&models.Item{}).
				Where("id = ?", item.ID).
				Updates(map[string]any{
					"stock":  newStock,
					"status": newStatus,
				}).Error; err != nil {
				logrus.Errorf("item adjust stock update failed for id %d: %v", item.ID, err)
				return errWrap.WrapError(errConstant.ErrSQLError)
			}
		}

		return nil
	})
}

func (i *ItemRepository) Delete(ctx context.Context, itemUUID string) error {
	result := i.db.WithContext(ctx).Where("uuid = ?", itemUUID).Delete(&models.Item{})
	if result.Error != nil {
		logrus.Errorf("item delete query failed for uuid %s: %v", itemUUID, result.Error)
		return errWrap.WrapError(errConstant.ErrSQLError)
	}
	if result.RowsAffected == 0 {
		return errWrap.WrapError(errItem.ErrItemNotFound)
	}
	return nil
}
