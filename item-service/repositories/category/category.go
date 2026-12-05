package repositories

import (
	"context"
	"errors"
	"fmt"
	errWrap "item-service/common/error"
	errConstant "item-service/constants/error"
	errCategory "item-service/constants/error/category"
	"item-service/domain/dto"
	"item-service/domain/models"
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CategoryRepository struct {
	db *gorm.DB
}

type ICategoryRepository interface {
	FindAllWithPagination(context.Context, *dto.CategoryRequestParam) ([]models.Category, int64, error)
	FindAllWithoutPagination(context.Context) ([]models.Category, error)
	FindByUUID(context.Context, string) (*models.Category, error)
	FindByCode(context.Context, string) (*models.Category, error)
	HasItems(context.Context, uint) (bool, error)
	Create(context.Context, *models.Category) (*models.Category, error)
	Update(context.Context, string, *models.Category) (*models.Category, error)
	Delete(context.Context, string) error
}

var allowedCategorySortColumns = map[string]string{
	"created_at": "created_at",
	"createdat":  "created_at",
	"updated_at": "updated_at",
	"updatedat":  "updated_at",
	"name":       "name",
	"code":       "code",
}

func NewCategoryRepository(db *gorm.DB) ICategoryRepository {
	return &CategoryRepository{db: db}
}

func buildCategorySort(sortColumn, sortOrder *string) string {
	column := "created_at"
	order := "desc"

	if sortColumn != nil {
		if allowed, ok := allowedCategorySortColumns[strings.ToLower(strings.TrimSpace(*sortColumn))]; ok {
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

func (c *CategoryRepository) FindAllWithPagination(
	ctx context.Context,
	param *dto.CategoryRequestParam,
) ([]models.Category, int64, error) {
	var (
		categories []models.Category
		total      int64
	)

	sort := buildCategorySort(param.SortColumn, param.SortOrder)
	limit := param.Limit
	offset := (param.Page - 1) * limit

	query := c.db.WithContext(ctx).Model(&models.Category{})
	if param.Search != nil && strings.TrimSpace(*param.Search) != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(strings.TrimSpace(*param.Search)))
		searchPattern := "%" + escaped + "%"
		query = query.Where(`LOWER(name) LIKE ? ESCAPE '\' OR LOWER(code) LIKE ? ESCAPE '\'`, searchPattern, searchPattern)
	}

	if err := query.Count(&total).Error; err != nil {
		logrus.Errorf("category count query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	if err := query.Limit(limit).Offset(offset).Order(sort).Find(&categories).Error; err != nil {
		logrus.Errorf("category pagination query failed: %v", err)
		return nil, 0, errWrap.WrapError(errConstant.ErrSQLError)
	}

	return categories, total, nil
}

func (c *CategoryRepository) FindAllWithoutPagination(ctx context.Context) ([]models.Category, error) {
	var categories []models.Category
	err := c.db.
		WithContext(ctx).
		Order("name asc").
		Find(&categories).
		Error
	if err != nil {
		logrus.Errorf("category list query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return categories, nil
}

func (c *CategoryRepository) FindByUUID(ctx context.Context, categoryUUID string) (*models.Category, error) {
	var category models.Category
	err := c.db.
		WithContext(ctx).
		Where("uuid = ?", categoryUUID).
		First(&category).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errWrap.WrapError(errCategory.ErrCategoryNotFound)
		}
		logrus.Errorf("category find by uuid query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &category, nil
}

func (c *CategoryRepository) FindByCode(ctx context.Context, code string) (*models.Category, error) {
	var category models.Category
	err := c.db.
		WithContext(ctx).
		Where("code = ?", code).
		First(&category).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		logrus.Errorf("category find by code query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &category, nil
}

func (c *CategoryRepository) HasItems(ctx context.Context, categoryID uint) (bool, error) {
	var count int64
	err := c.db.
		WithContext(ctx).
		Model(&models.Item{}).
		Where("category_id = ?", categoryID).
		Count(&count).
		Error
	if err != nil {
		logrus.Errorf("category has items query failed: %v", err)
		return false, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return count > 0, nil
}

func (c *CategoryRepository) Create(ctx context.Context, req *models.Category) (*models.Category, error) {
	category := models.Category{
		UUID:        uuid.New(),
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
	}

	if err := c.db.WithContext(ctx).Create(&category).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errCategory.ErrCategoryCodeExists
		}
		logrus.Errorf("category create query failed: %v", err)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	return &category, nil
}

func (c *CategoryRepository) Update(ctx context.Context, categoryUUID string, req *models.Category) (*models.Category, error) {
	updates := map[string]any{
		"code":        req.Code,
		"name":        req.Name,
		"description": req.Description,
	}

	result := c.db.WithContext(ctx).Model(&models.Category{}).Where("uuid = ?", categoryUUID).Updates(updates)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			return nil, errCategory.ErrCategoryCodeExists
		}
		logrus.Errorf("category update query failed: %v", result.Error)
		return nil, errWrap.WrapError(errConstant.ErrSQLError)
	}
	if result.RowsAffected == 0 {
		return nil, errWrap.WrapError(errCategory.ErrCategoryNotFound)
	}

	return c.FindByUUID(ctx, categoryUUID)
}

func (c *CategoryRepository) Delete(ctx context.Context, categoryUUID string) error {
	return c.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var category models.Category
		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("uuid = ?", categoryUUID).
			First(&category).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errWrap.WrapError(errCategory.ErrCategoryNotFound)
			}
			logrus.Errorf("category lock for delete failed: %v", err)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}

		var itemCount int64
		if err := tx.Model(&models.Item{}).Where("category_id = ?", category.ID).Count(&itemCount).Error; err != nil {
			logrus.Errorf("category has items query failed during delete: %v", err)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}
		if itemCount > 0 {
			return errCategory.ErrCategoryHasItems
		}

		result := tx.Where("id = ?", category.ID).Delete(&models.Category{})
		if result.Error != nil {
			logrus.Errorf("category delete query failed: %v", result.Error)
			return errWrap.WrapError(errConstant.ErrSQLError)
		}
		if result.RowsAffected == 0 {
			return errWrap.WrapError(errCategory.ErrCategoryNotFound)
		}
		return nil
	})
}
