package controllers

import (
	"errors"
	errValidation "item-service/common/error"
	"item-service/common/response"
	errConstant "item-service/constants/error"
	errCategory "item-service/constants/error/category"
	errItem "item-service/constants/error/item"
	"item-service/domain/dto"
	"item-service/services"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

const (
	maxJSONBodyBytes      int64 = 1 << 20
	maxMultipartBodyBytes int64 = 55 << 20 // 55 MiB (10 x 5 MiB images + multipart overhead)
)

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		for _, tag := range []string{"json", "form"} {
			name := strings.SplitN(fld.Tag.Get(tag), ",", 2)[0]
			if name != "" && name != "-" {
				return name
			}
		}
		return fld.Name
	})
	return v
}

type ItemController struct {
	service services.IServiceRegistry
}

type IItemController interface {
	GetAllWithPagination(*gin.Context)
	GetAllWithoutPagination(*gin.Context)
	GetByUUID(*gin.Context)
	Create(*gin.Context)
	Update(*gin.Context)
	UpdateStatus(*gin.Context)
	AdjustStock(*gin.Context)
	Delete(*gin.Context)
}

func NewItemController(service services.IServiceRegistry) IItemController {
	return &ItemController{service: service}
}

func httpStatusForItemError(err error) int {
	switch {
	case errors.Is(err, errConstant.ErrUnauthorized),
		errors.Is(err, errConstant.ErrInvalidToken):
		return http.StatusUnauthorized
	case errors.Is(err, errConstant.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, errItem.ErrItemNotFound),
		errors.Is(err, errCategory.ErrCategoryNotFound):
		return http.StatusNotFound
	case errors.Is(err, errItem.ErrItemCodeExists),
		errors.Is(err, errItem.ErrItemInsufficientStock),
		errors.Is(err, errItem.ErrItemNotAvailable),
		errors.Is(err, errItem.ErrIdempotencyKeyConflict):
		return http.StatusConflict
	case errors.Is(err, errConstant.ErrTooManyRequests):
		return http.StatusTooManyRequests
	case errors.Is(err, errConstant.ErrSizeTooBig):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, errConstant.ErrInvalidUUID),
		errors.Is(err, errConstant.ErrInvalidUploadFile),
		errors.Is(err, errConstant.ErrInvalidFileType),
		errors.Is(err, errItem.ErrItemInvalidStatus),
		errors.Is(err, errItem.ErrItemInvalidQuantity):
		return http.StatusBadRequest
	case errors.Is(err, errConstant.ErrInternalServerError),
		errors.Is(err, errConstant.ErrSQLError):
		return http.StatusInternalServerError
	default:
		if errConstant.ErrMapping(err) {
			return http.StatusBadRequest
		}
		return http.StatusInternalServerError
	}
}

func (ctrl *ItemController) GetAllWithPagination(c *gin.Context) {
	var params dto.ItemRequestParam
	if err := c.ShouldBindQuery(&params); err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	if err := validate.Struct(params); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := ctrl.service.GetItem().GetAllWithPagination(c.Request.Context(), &params)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: result,
		Gin:  c,
	})
}

func (ctrl *ItemController) GetAllWithoutPagination(c *gin.Context) {
	var categoryUUID *string
	if q := c.Query("categoryUUID"); q != "" {
		categoryUUID = &q
	}

	result, err := ctrl.service.GetItem().GetAllWithoutPagination(c.Request.Context(), categoryUUID)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: result,
		Gin:  c,
	})
}

func (ctrl *ItemController) GetByUUID(c *gin.Context) {
	result, err := ctrl.service.GetItem().GetByUUID(c.Request.Context(), c.Param("uuid"))
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: result,
		Gin:  c,
	})
}

func (ctrl *ItemController) Create(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMultipartBodyBytes)
	defer func() {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
	}()

	var request dto.ItemRequest
	if err := c.ShouldBindWith(&request, binding.FormMultipart); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			response.HttpResponse(response.ParamHTTPResp{
				Code: http.StatusRequestEntityTooLarge,
				Err:  errConstant.ErrSizeTooBig,
				Gin:  c,
			})
			return
		}
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	request.Code = strings.TrimSpace(request.Code)
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)
	request.CategoryID = strings.TrimSpace(request.CategoryID)

	if err := validate.Struct(request); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := ctrl.service.GetItem().Create(c.Request.Context(), &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusCreated,
		Data: result,
		Gin:  c,
	})
}

func (ctrl *ItemController) Update(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMultipartBodyBytes)
	defer func() {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
	}()

	var request dto.UpdateItemRequest
	if err := c.ShouldBindWith(&request, binding.FormMultipart); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			response.HttpResponse(response.ParamHTTPResp{
				Code: http.StatusRequestEntityTooLarge,
				Err:  errConstant.ErrSizeTooBig,
				Gin:  c,
			})
			return
		}
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	request.Code = strings.TrimSpace(request.Code)
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)
	request.CategoryID = strings.TrimSpace(request.CategoryID)
	request.Status = strings.TrimSpace(request.Status)

	if err := validate.Struct(request); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := ctrl.service.GetItem().Update(c.Request.Context(), c.Param("uuid"), &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: result,
		Gin:  c,
	})
}

func (ctrl *ItemController) UpdateStatus(c *gin.Context) {
	var request dto.UpdateItemStatusRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBodyBytes)
	if err := c.ShouldBindJSON(&request); err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	if err := validate.Struct(request); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	if err := ctrl.service.GetItem().UpdateStatus(c.Request.Context(), &request); err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Gin:  c,
	})
}

func (ctrl *ItemController) AdjustStock(c *gin.Context) {
	var request dto.AdjustItemStockRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBodyBytes)
	if err := c.ShouldBindJSON(&request); err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	request.Action = strings.ToLower(strings.TrimSpace(request.Action))

	if err := validate.Struct(request); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	if err := ctrl.service.GetItem().AdjustStock(c.Request.Context(), &request); err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Gin:  c,
	})
}

func (ctrl *ItemController) Delete(c *gin.Context) {
	if err := ctrl.service.GetItem().Delete(c.Request.Context(), c.Param("uuid")); err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForItemError(err),
			Err:  err,
			Gin:  c,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Gin:  c,
	})
}
