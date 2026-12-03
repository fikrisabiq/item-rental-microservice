package services

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"item-service/common/r2"
	"item-service/common/util"
	"item-service/constants"
	errConstant "item-service/constants/error"
	errItem "item-service/constants/error/item"
	"item-service/domain/dto"
	"item-service/domain/models"
	"item-service/repositories"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type ItemService struct {
	repository repositories.IRepositoryRegistry
	r2         r2.IR2Client
}

type IItemService interface {
	GetAllWithPagination(context.Context, *dto.ItemRequestParam) (*util.PaginationResult, error)
	GetAllWithoutPagination(context.Context, *string) ([]dto.ItemResponse, error)
	GetByUUID(context.Context, string) (*dto.ItemResponse, error)
	Create(context.Context, *dto.ItemRequest) (*dto.ItemResponse, error)
	Update(context.Context, string, *dto.UpdateItemRequest) (*dto.ItemResponse, error)
	UpdateStatus(context.Context, *dto.UpdateItemStatusRequest) error
	Delete(context.Context, string) error
}

var allowedImageMimeTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

func NewItemService(repository repositories.IRepositoryRegistry, r2Client r2.IR2Client) IItemService {
	return &ItemService{
		repository: repository,
		r2:         r2Client,
	}
}

func mapItemToResponse(item models.Item, formatPrice bool) dto.ItemResponse {
	var price any = item.PricePerDay
	if formatPrice {
		priceFloat := float64(item.PricePerDay)
		price = util.RupiahFormat(&priceFloat)
	}

	var categorySummary *dto.ItemCategorySummary
	if item.Category.ID != 0 {
		categorySummary = &dto.ItemCategorySummary{
			UUID: item.Category.UUID,
			Code: item.Category.Code,
			Name: item.Category.Name,
		}
	}

	return dto.ItemResponse{
		UUID:        item.UUID,
		Code:        item.Code,
		Name:        item.Name,
		Description: item.Description,
		PricePerDay: price,
		Stock:       item.Stock,
		Status:      item.Status.GetStatusString(),
		Category:    categorySummary,
		Images:      item.Images,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
}

func (i *ItemService) resolveCategoryFilter(ctx context.Context, categoryUUID *string) (*uint, error) {
	if categoryUUID == nil || *categoryUUID == "" {
		return nil, nil
	}

	if _, err := uuid.Parse(*categoryUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	category, err := i.repository.GetCategory().FindByUUID(ctx, *categoryUUID)
	if err != nil {
		return nil, err
	}

	return &category.ID, nil
}

func (i *ItemService) GetAllWithPagination(
	ctx context.Context,
	param *dto.ItemRequestParam,
) (*util.PaginationResult, error) {
	categoryID, err := i.resolveCategoryFilter(ctx, param.CategoryUUID)
	if err != nil {
		return nil, err
	}

	items, total, err := i.repository.GetItem().FindAllWithPagination(ctx, param, categoryID)
	if err != nil {
		return nil, err
	}

	results := make([]dto.ItemResponse, 0, len(items))
	for _, item := range items {
		results = append(results, mapItemToResponse(item, false))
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

func (i *ItemService) GetAllWithoutPagination(ctx context.Context, categoryUUID *string) ([]dto.ItemResponse, error) {
	categoryID, err := i.resolveCategoryFilter(ctx, categoryUUID)
	if err != nil {
		return nil, err
	}

	items, err := i.repository.GetItem().FindAllWithoutPagination(ctx, categoryID)
	if err != nil {
		return nil, err
	}

	results := make([]dto.ItemResponse, 0, len(items))
	for _, item := range items {
		results = append(results, mapItemToResponse(item, false))
	}

	return results, nil
}

func (i *ItemService) GetByUUID(ctx context.Context, itemUUID string) (*dto.ItemResponse, error) {
	if _, err := uuid.Parse(itemUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	item, err := i.repository.GetItem().FindByUUID(ctx, itemUUID)
	if err != nil {
		return nil, err
	}

	result := mapItemToResponse(*item, true)
	return &result, nil
}

func (i *ItemService) validateUpload(images []multipart.FileHeader) error {
	if len(images) == 0 {
		return errConstant.ErrInvalidUploadFile
	}

	const maxFileSize = 5 * 1024 * 1024
	for _, image := range images {
		if image.Size <= 0 {
			return errConstant.ErrInvalidUploadFile
		}
		if image.Size > maxFileSize {
			return errConstant.ErrSizeTooBig
		}
	}

	return nil
}

func (i *ItemService) processAndUploadImage(ctx context.Context, image multipart.FileHeader) (string, error) {
	file, err := image.Open()
	if err != nil {
		return "", err
	}
	defer file.Close()

	buffer := new(bytes.Buffer)
	if _, err = io.Copy(buffer, file); err != nil {
		return "", err
	}

	data := buffer.Bytes()
	detectedType := http.DetectContentType(data)
	ext, ok := allowedImageMimeTypes[detectedType]
	if !ok {
		return "", errConstant.ErrInvalidFileType
	}

	objectKey := fmt.Sprintf("items/%s-%s%s", time.Now().Format("20060102150405"), uuid.New().String(), ext)
	url, err := i.r2.UploadFile(ctx, objectKey, data)
	if err != nil {
		return "", err
	}

	return url, nil
}

func (i *ItemService) uploadImages(ctx context.Context, images []multipart.FileHeader) ([]string, error) {
	if err := i.validateUpload(images); err != nil {
		return nil, err
	}

	urls := make([]string, 0, len(images))
	for _, image := range images {
		url, err := i.processAndUploadImage(ctx, image)
		if err != nil {
			return nil, err
		}
		urls = append(urls, url)
	}

	return urls, nil
}

func (i *ItemService) Create(ctx context.Context, request *dto.ItemRequest) (*dto.ItemResponse, error) {
	category, err := i.repository.GetCategory().FindByUUID(ctx, request.CategoryID)
	if err != nil {
		return nil, err
	}

	existing, err := i.repository.GetItem().FindByCode(ctx, request.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errItem.ErrItemCodeExists
	}

	imageURLs, err := i.uploadImages(ctx, request.Images)
	if err != nil {
		return nil, err
	}

	item, err := i.repository.GetItem().Create(ctx, &models.Item{
		CategoryID:  category.ID,
		Code:        request.Code,
		Name:        request.Name,
		Description: request.Description,
		PricePerDay: request.PricePerDay,
		Stock:       request.Stock,
		Status:      constants.Available,
		Images:      imageURLs,
	})
	if err != nil {
		return nil, err
	}

	response := mapItemToResponse(*item, false)
	return &response, nil
}

func (i *ItemService) Update(
	ctx context.Context,
	itemUUID string,
	request *dto.UpdateItemRequest,
) (*dto.ItemResponse, error) {
	if _, err := uuid.Parse(itemUUID); err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	item, err := i.repository.GetItem().FindByUUID(ctx, itemUUID)
	if err != nil {
		return nil, err
	}

	category, err := i.repository.GetCategory().FindByUUID(ctx, request.CategoryID)
	if err != nil {
		return nil, err
	}

	if request.Code != item.Code {
		existing, err := i.repository.GetItem().FindByCode(ctx, request.Code)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, errItem.ErrItemCodeExists
		}
	}

	status := item.Status
	if request.Status != "" {
		parsedStatus, ok := constants.ItemStatusName(request.Status).GetStatusInt()
		if !ok {
			return nil, errItem.ErrItemInvalidStatus
		}
		status = parsedStatus
	}

	var imageURLs []string
	if len(request.Images) == 0 {
		imageURLs = item.Images
	} else {
		imageURLs, err = i.uploadImages(ctx, request.Images)
		if err != nil {
			return nil, err
		}
	}

	updated, err := i.repository.GetItem().Update(ctx, itemUUID, &models.Item{
		CategoryID:  category.ID,
		Code:        request.Code,
		Name:        request.Name,
		Description: request.Description,
		PricePerDay: request.PricePerDay,
		Stock:       request.Stock,
		Status:      status,
		Images:      imageURLs,
	})
	if err != nil {
		return nil, err
	}

	response := mapItemToResponse(*updated, false)
	return &response, nil
}

func (i *ItemService) UpdateStatus(ctx context.Context, request *dto.UpdateItemStatusRequest) error {
	status, ok := request.Status.GetStatusInt()
	if !ok {
		return errItem.ErrItemInvalidStatus
	}

	for _, id := range request.ItemIDs {
		if _, err := uuid.Parse(id); err != nil {
			return errConstant.ErrInvalidUUID
		}

		if _, err := i.repository.GetItem().FindByUUID(ctx, id); err != nil {
			return err
		}

		if err := i.repository.GetItem().UpdateStatus(ctx, status, id); err != nil {
			return err
		}
	}

	return nil
}

func (i *ItemService) Delete(ctx context.Context, itemUUID string) error {
	if _, err := uuid.Parse(itemUUID); err != nil {
		return errConstant.ErrInvalidUUID
	}

	if _, err := i.repository.GetItem().FindByUUID(ctx, itemUUID); err != nil {
		return err
	}

	return i.repository.GetItem().Delete(ctx, itemUUID)
}
