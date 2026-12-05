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
	"math"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

const (
	maxUploadImages = 10
	maxImageSize    = 5 * 1024 * 1024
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
	AdjustStock(context.Context, *dto.AdjustItemStockRequest) error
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

func mapItemToResponse(item models.Item) dto.ItemResponse {
	var categorySummary *dto.ItemCategorySummary
	if item.Category.ID != 0 {
		categorySummary = &dto.ItemCategorySummary{
			UUID: item.Category.UUID,
			Code: item.Category.Code,
			Name: item.Category.Name,
		}
	}

	images := []string(item.Images)
	if images == nil {
		images = []string{}
	}

	return dto.ItemResponse{
		UUID:        item.UUID,
		Code:        item.Code,
		Name:        item.Name,
		Description: item.Description,
		PricePerDay: item.PricePerDay,
		Stock:       item.Stock,
		Status:      item.Status.GetStatusString(),
		Category:    categorySummary,
		Images:      images,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
}

func (i *ItemService) resolveCategoryFilter(ctx context.Context, categoryUUID *string) (*uint, error) {
	if categoryUUID == nil || strings.TrimSpace(*categoryUUID) == "" {
		return nil, nil
	}

	trimmed := strings.TrimSpace(*categoryUUID)
	parsed, err := uuid.Parse(trimmed)
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	category, err := i.repository.GetCategory().FindByUUID(ctx, parsed.String())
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
		results = append(results, mapItemToResponse(item))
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
		results = append(results, mapItemToResponse(item))
	}

	return results, nil
}

func (i *ItemService) GetByUUID(ctx context.Context, itemUUID string) (*dto.ItemResponse, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(itemUUID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	item, err := i.repository.GetItem().FindByUUID(ctx, parsed.String())
	if err != nil {
		return nil, err
	}

	result := mapItemToResponse(*item)
	return &result, nil
}

func (i *ItemService) validateUpload(images []multipart.FileHeader) error {
	if len(images) == 0 || len(images) > maxUploadImages {
		return errConstant.ErrInvalidUploadFile
	}

	for _, image := range images {
		if image.Size <= 0 {
			return errConstant.ErrInvalidUploadFile
		}
		if image.Size > maxImageSize {
			return errConstant.ErrSizeTooBig
		}
	}

	return nil
}

func (i *ItemService) processAndUploadImage(ctx context.Context, image multipart.FileHeader) (string, string, error) {
	file, err := image.Open()
	if err != nil {
		return "", "", err
	}
	defer file.Close()

	buffer := new(bytes.Buffer)
	if _, err = io.Copy(buffer, io.LimitReader(file, maxImageSize+1)); err != nil {
		return "", "", err
	}

	data := buffer.Bytes()
	if len(data) == 0 {
		return "", "", errConstant.ErrInvalidUploadFile
	}
	if len(data) > maxImageSize {
		return "", "", errConstant.ErrSizeTooBig
	}

	detectedType := http.DetectContentType(data)
	ext, ok := allowedImageMimeTypes[detectedType]
	if !ok {
		return "", "", errConstant.ErrInvalidFileType
	}

	objectKey := fmt.Sprintf("items/%s-%s%s", time.Now().Format("20060102150405"), uuid.New().String(), ext)
	url, err := i.r2.UploadFile(ctx, objectKey, data)
	if err != nil {
		return "", "", err
	}

	return url, objectKey, nil
}

func (i *ItemService) cleanupUploadedKeys(ctx context.Context, keys []string) {
	for _, key := range keys {
		if err := i.r2.DeleteFile(ctx, key); err != nil {
			logrus.Warnf("failed to cleanup r2 object %s: %v", key, err)
		}
	}
}

func (i *ItemService) cleanupImageURLs(ctx context.Context, urls []string) {
	for _, u := range urls {
		if key, ok := i.r2.ExtractObjectKey(u); ok {
			if err := i.r2.DeleteFile(ctx, key); err != nil {
				logrus.Warnf("failed to delete replaced r2 object %s: %v", key, err)
			}
		}
	}
}

func (i *ItemService) uploadImages(ctx context.Context, images []multipart.FileHeader) ([]string, []string, error) {
	if err := i.validateUpload(images); err != nil {
		return nil, nil, err
	}

	urls := make([]string, 0, len(images))
	keys := make([]string, 0, len(images))
	for _, image := range images {
		url, key, err := i.processAndUploadImage(ctx, image)
		if err != nil {
			i.cleanupUploadedKeys(context.WithoutCancel(ctx), keys)
			return nil, nil, err
		}
		urls = append(urls, url)
		keys = append(keys, key)
	}

	return urls, keys, nil
}

func (i *ItemService) Create(ctx context.Context, request *dto.ItemRequest) (*dto.ItemResponse, error) {
	code := strings.TrimSpace(request.Code)
	name := strings.TrimSpace(request.Name)
	description := strings.TrimSpace(request.Description)
	parsedCategoryUUID, err := uuid.Parse(strings.TrimSpace(request.CategoryID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	category, err := i.repository.GetCategory().FindByUUID(ctx, parsedCategoryUUID.String())
	if err != nil {
		return nil, err
	}

	existing, err := i.repository.GetItem().FindByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, errItem.ErrItemCodeExists
	}

	imageURLs, uploadedKeys, err := i.uploadImages(ctx, request.Images)
	if err != nil {
		return nil, err
	}

	status := constants.Available
	if request.Stock == 0 {
		status = constants.Rented
	}

	item, err := i.repository.GetItem().Create(ctx, &models.Item{
		CategoryID:  category.ID,
		Code:        code,
		Name:        name,
		Description: description,
		PricePerDay: request.PricePerDay,
		Stock:       request.Stock,
		Status:      status,
		Images:      imageURLs,
	})
	if err != nil {
		i.cleanupUploadedKeys(context.WithoutCancel(ctx), uploadedKeys)
		return nil, err
	}

	response := mapItemToResponse(*item)
	return &response, nil
}

func (i *ItemService) Update(
	ctx context.Context,
	itemUUID string,
	request *dto.UpdateItemRequest,
) (*dto.ItemResponse, error) {
	parsedItemUUID, err := uuid.Parse(strings.TrimSpace(itemUUID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}
	canonicalItemUUID := parsedItemUUID.String()

	item, err := i.repository.GetItem().FindByUUID(ctx, canonicalItemUUID)
	if err != nil {
		return nil, err
	}

	parsedCategoryUUID, err := uuid.Parse(strings.TrimSpace(request.CategoryID))
	if err != nil {
		return nil, errConstant.ErrInvalidUUID
	}

	category, err := i.repository.GetCategory().FindByUUID(ctx, parsedCategoryUUID.String())
	if err != nil {
		return nil, err
	}

	code := strings.TrimSpace(request.Code)
	name := strings.TrimSpace(request.Name)
	description := strings.TrimSpace(request.Description)

	if code != item.Code {
		existing, err := i.repository.GetItem().FindByCode(ctx, code)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, errItem.ErrItemCodeExists
		}
	}

	var explicitStatus *constants.ItemStatus
	if request.Status != "" {
		parsedStatus, ok := constants.ItemStatusName(strings.TrimSpace(request.Status)).GetStatusInt()
		if !ok {
			return nil, errItem.ErrItemInvalidStatus
		}
		explicitStatus = &parsedStatus
	}

	var (
		imageURLs     []string
		uploadedKeys  []string
		replaceImages bool
	)
	if len(request.Images) > 0 {
		imageURLs, uploadedKeys, err = i.uploadImages(ctx, request.Images)
		if err != nil {
			return nil, err
		}
		replaceImages = true
	}

	updated, replacedImages, err := i.repository.GetItem().Update(ctx, canonicalItemUUID, &models.Item{
		CategoryID:  category.ID,
		Code:        code,
		Name:        name,
		Description: description,
		PricePerDay: request.PricePerDay,
		Images:      imageURLs,
	}, request.Stock, explicitStatus, replaceImages)
	if err != nil {
		if len(uploadedKeys) > 0 {
			i.cleanupUploadedKeys(context.WithoutCancel(ctx), uploadedKeys)
		}
		return nil, err
	}

	if len(replacedImages) > 0 {
		i.cleanupImageURLs(context.WithoutCancel(ctx), replacedImages)
	}

	response := mapItemToResponse(*updated)
	return &response, nil
}

func (i *ItemService) UpdateStatus(ctx context.Context, request *dto.UpdateItemStatusRequest) error {
	status, ok := request.Status.GetStatusInt()
	if !ok {
		return errItem.ErrItemInvalidStatus
	}

	uniqueIDs := make([]string, 0, len(request.ItemIDs))
	seen := make(map[string]struct{}, len(request.ItemIDs))
	for _, id := range request.ItemIDs {
		parsed, err := uuid.Parse(strings.TrimSpace(id))
		if err != nil {
			return errConstant.ErrInvalidUUID
		}
		normalized := parsed.String()
		if _, exists := seen[normalized]; !exists {
			seen[normalized] = struct{}{}
			uniqueIDs = append(uniqueIDs, normalized)
		}
	}

	if len(uniqueIDs) == 0 {
		return errConstant.ErrInvalidUUID
	}

	return i.repository.GetItem().UpdateStatusBatch(ctx, status, uniqueIDs)
}

func (i *ItemService) AdjustStock(ctx context.Context, request *dto.AdjustItemStockRequest) error {
	if request == nil || len(request.Items) == 0 {
		return errItem.ErrItemInvalidQuantity
	}

	action := strings.ToLower(strings.TrimSpace(request.Action))
	if action != "deduct" && action != "restore" {
		return errItem.ErrItemInvalidStatus
	}

	quantities := make(map[string]int, len(request.Items))
	for _, entry := range request.Items {
		parsed, err := uuid.Parse(strings.TrimSpace(entry.ItemID))
		if err != nil {
			return errConstant.ErrInvalidUUID
		}
		if entry.Quantity <= 0 || entry.Quantity > math.MaxInt32 {
			return errItem.ErrItemInvalidQuantity
		}
		id := parsed.String()
		if entry.Quantity > math.MaxInt32-quantities[id] {
			return errItem.ErrItemInvalidQuantity
		}
		quantities[id] += entry.Quantity
	}

	idempotencyKey := strings.TrimSpace(request.IdempotencyKey)
	return i.repository.GetItem().AdjustStockBatch(ctx, idempotencyKey, action, quantities)
}

func (i *ItemService) Delete(ctx context.Context, itemUUID string) error {
	parsed, err := uuid.Parse(strings.TrimSpace(itemUUID))
	if err != nil {
		return errConstant.ErrInvalidUUID
	}
	canonicalUUID := parsed.String()

	if _, err := i.repository.GetItem().FindByUUID(ctx, canonicalUUID); err != nil {
		return err
	}

	// Retain R2 objects on soft-delete so historical orders and soft-delete recovery remain intact.
	return i.repository.GetItem().Delete(ctx, canonicalUUID)
}
