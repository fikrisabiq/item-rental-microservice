package controllers

import (
	"errors"
	errValidation "item-service/common/error"
	"item-service/common/response"
	errConstant "item-service/constants/error"
	errCategory "item-service/constants/error/category"
	"item-service/domain/dto"
	"item-service/services"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

const maxJSONBodyBytes int64 = 1 << 20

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

type CategoryController struct {
	service services.IServiceRegistry
}

type ICategoryController interface {
	GetAllWithPagination(*gin.Context)
	GetAllWithoutPagination(*gin.Context)
	GetByUUID(*gin.Context)
	Create(*gin.Context)
	Update(*gin.Context)
	Delete(*gin.Context)
}

func NewCategoryController(service services.IServiceRegistry) ICategoryController {
	return &CategoryController{service: service}
}

func httpStatusForCategoryError(err error) int {
	switch {
	case errors.Is(err, errConstant.ErrUnauthorized),
		errors.Is(err, errConstant.ErrInvalidToken):
		return http.StatusUnauthorized
	case errors.Is(err, errConstant.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, errCategory.ErrCategoryNotFound):
		return http.StatusNotFound
	case errors.Is(err, errCategory.ErrCategoryCodeExists),
		errors.Is(err, errCategory.ErrCategoryHasItems):
		return http.StatusConflict
	case errors.Is(err, errConstant.ErrTooManyRequests):
		return http.StatusTooManyRequests
	case errors.Is(err, errConstant.ErrInvalidUUID):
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

func (ctrl *CategoryController) GetAllWithPagination(c *gin.Context) {
	var params dto.CategoryRequestParam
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

	result, err := ctrl.service.GetCategory().GetAllWithPagination(c.Request.Context(), &params)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForCategoryError(err),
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

func (ctrl *CategoryController) GetAllWithoutPagination(c *gin.Context) {
	result, err := ctrl.service.GetCategory().GetAllWithoutPagination(c.Request.Context())
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForCategoryError(err),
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

func (ctrl *CategoryController) GetByUUID(c *gin.Context) {
	result, err := ctrl.service.GetCategory().GetByUUID(c.Request.Context(), c.Param("uuid"))
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForCategoryError(err),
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

func (ctrl *CategoryController) Create(c *gin.Context) {
	var request dto.CategoryRequest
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

	request.Code = strings.TrimSpace(request.Code)
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)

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

	result, err := ctrl.service.GetCategory().Create(c.Request.Context(), &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForCategoryError(err),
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

func (ctrl *CategoryController) Update(c *gin.Context) {
	var request dto.UpdateCategoryRequest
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

	request.Code = strings.TrimSpace(request.Code)
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)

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

	result, err := ctrl.service.GetCategory().Update(c.Request.Context(), c.Param("uuid"), &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForCategoryError(err),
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

func (ctrl *CategoryController) Delete(c *gin.Context) {
	if err := ctrl.service.GetCategory().Delete(c.Request.Context(), c.Param("uuid")); err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForCategoryError(err),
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
