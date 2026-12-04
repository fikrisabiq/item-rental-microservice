package services

import (
	"context"
	"item-service/common/util"
	errConstant "item-service/constants/error"
	errCategory "item-service/constants/error/category"
	"item-service/domain/dto"
	"item-service/domain/models"
	"item-service/repositories"
	"strings"

	"github.com/google/uuid"
)

type CategoryService struct {
	repository repositories.IRepositoryRegistry
}

type ICategoryService interface {
	GetAllWithPagination(context.Context, *dto.CategoryRequestParam) (*util.PaginationResult, error)
	GetAllWithoutPagination(context.Context) ([]dto.CategoryResponse, error)
	GetByUUID(context.Context, string) (*dto.CategoryResponse, error)
	Create(context.Context, *dto.CategoryRequest) (*dto.CategoryResponse, error)
	Update(context.Context, string, *dto.UpdateCategoryRequest) (*dto.CategoryResponse, error)
	Delete(context.Context, string) error
}

func NewCategoryService(repository repositories.IRepositoryRegistry) ICategoryService {
	return &CategoryService{repository: repository}
}

func (c *CategoryService) GetAllWithPagination(
	ctx context.Context,
	param *dto.CategoryRequestParam,
) (*util.PaginationResult, error) {
	categories, total, err := c.repository.GetCategory().FindAllWithPagination(ctx, param)
	if err != nil {
		return nil, err
	}

	results := make([]dto.CategoryResponse, 0, len(categories))
	for _, category := range categories {
		results = append(results, dto.CategoryResponse{
			UUID:        category.UUID,
			Code:        category.Code,
			Name:        category.Name,
			Description: category.Description,
			CreatedAt:   category.CreatedAt,
			UpdatedAt:   category.UpdatedAt,
		})
	}

	pagination := util.PaginationParam{
		Count: total,
		Page:  param.Page,
		Limit: param.Limit,
		Data:  results,
	}

	response := util.GeneratePagination(pagination)
	return &response, nil
}

func (c *CategoryService) GetAllWithoutPagination(ctx context.Context) ([]dto.CategoryResponse, error) {
	categories, err := c.repository.GetCategory().FindAllWithoutPagination(ctx)
	if err != nil {
		return nil, err
	}

	results := make([]dto.CategoryResponse, 0, len(categories))
	for _, category := range categories {
		results = append(results, dto.CategoryResponse{
			UUID:        category.UUID,
			Code:        category.Code,
			Name:        category.Name,
			Description: category.Description,
			CreatedAt:   category.CreatedAt,
			UpdatedAt:   category.UpdatedAt,
		})
	}

	return results, nil
}

func (c *CategoryService) GetByUUID(ctx context.Context, categoryUUID string) (*dto.CategoryResponse, error) {
	if _, err := uuid.Parse(categoryUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	category, err := c.repository.GetCategory().FindByUUID(ctx, categoryUUID)
	if err != nil {
		return nil, err
	}

	result := dto.CategoryResponse{
		UUID:        category.UUID,
		Code:        category.Code,
		Name:        category.Name,
		Description: category.Description,
		CreatedAt:   category.CreatedAt,
		UpdatedAt:   category.UpdatedAt,
	}

	return &result, nil
}

func (c *CategoryService) Create(ctx context.Context, request *dto.CategoryRequest) (*dto.CategoryResponse, error) {
	code := strings.TrimSpace(request.Code)
	name := strings.TrimSpace(request.Name)
	description := strings.TrimSpace(request.Description)

	existing, err := c.repository.GetCategory().FindByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errCategory.ErrCategoryCodeExists
	}

	category, err := c.repository.GetCategory().Create(ctx, &models.Category{
		Code:        code,
		Name:        name,
		Description: description,
	})
	if err != nil {
		return nil, err
	}

	response := dto.CategoryResponse{
		UUID:        category.UUID,
		Code:        category.Code,
		Name:        category.Name,
		Description: category.Description,
		CreatedAt:   category.CreatedAt,
		UpdatedAt:   category.UpdatedAt,
	}

	return &response, nil
}

func (c *CategoryService) Update(
	ctx context.Context,
	categoryUUID string,
	request *dto.UpdateCategoryRequest,
) (*dto.CategoryResponse, error) {
	if _, err := uuid.Parse(categoryUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	category, err := c.repository.GetCategory().FindByUUID(ctx, categoryUUID)
	if err != nil {
		return nil, err
	}

	code := strings.TrimSpace(request.Code)
	name := strings.TrimSpace(request.Name)
	description := strings.TrimSpace(request.Description)

	if code != category.Code {
		existing, err := c.repository.GetCategory().FindByCode(ctx, code)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, errCategory.ErrCategoryCodeExists
		}
	}

	updated, err := c.repository.GetCategory().Update(ctx, categoryUUID, &models.Category{
		Code:        code,
		Name:        name,
		Description: description,
	})
	if err != nil {
		return nil, err
	}

	response := dto.CategoryResponse{
		UUID:        updated.UUID,
		Code:        updated.Code,
		Name:        updated.Name,
		Description: updated.Description,
		CreatedAt:   updated.CreatedAt,
		UpdatedAt:   updated.UpdatedAt,
	}

	return &response, nil
}

func (c *CategoryService) Delete(ctx context.Context, categoryUUID string) error {
	if _, err := uuid.Parse(categoryUUID); err != nil {
		return errConstant.ErrInvalidUUID
	}

	category, err := c.repository.GetCategory().FindByUUID(ctx, categoryUUID)
	if err != nil {
		return err
	}

	hasItems, err := c.repository.GetCategory().HasItems(ctx, category.ID)
	if err != nil {
		return err
	}
	if hasItems {
		return errCategory.ErrCategoryHasItems
	}

	return c.repository.GetCategory().Delete(ctx, categoryUUID)
}
