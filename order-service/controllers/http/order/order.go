package controllers

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	error2 "order-service/common/error"
	"order-service/common/response"
	errConstant "order-service/constants/error"
	errOrder "order-service/constants/error/order"
	"order-service/domain/dto"
	"order-service/services"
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

type OrderController struct {
	service services.IServiceRegistry
}

type IOrderController interface {
	GetAllWithPagination(*gin.Context)
	GetByUUID(*gin.Context)
	GetOrderByUserID(*gin.Context)
	Create(*gin.Context)
}

func NewOrderController(service services.IServiceRegistry) IOrderController {
	return &OrderController{service: service}
}

func httpStatusForOrderError(err error) int {
	switch {
	case errors.Is(err, errConstant.ErrUnauthorized),
		errors.Is(err, errConstant.ErrInvalidToken):
		return http.StatusUnauthorized
	case errors.Is(err, errConstant.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, errOrder.ErrOrderNotFound),
		errors.Is(err, errOrder.ErrItemNotFound):
		return http.StatusNotFound
	case errors.Is(err, errOrder.ErrItemNotAvailable),
		errors.Is(err, errOrder.ErrItemOutOfStock):
		return http.StatusConflict
	case errors.Is(err, errConstant.ErrTooManyRequests):
		return http.StatusTooManyRequests
	case errors.Is(err, errOrder.ErrInvalidUUID):
		return http.StatusBadRequest
	case errors.Is(err, errConstant.ErrSQLError),
		errors.Is(err, errConstant.ErrInternalServerError):
		return http.StatusInternalServerError
	default:
		if errConstant.ErrMapping(err) {
			return http.StatusBadRequest
		}
		return http.StatusInternalServerError
	}
}

func (o *OrderController) GetAllWithPagination(c *gin.Context) {
	var params dto.OrderRequestParam
	err := c.ShouldBindQuery(&params)
	if err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	if err = validate.Struct(params); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := error2.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Err:     err,
			Code:    http.StatusUnprocessableEntity,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := o.service.GetOrder().GetAllWithPagination(c.Request.Context(), &params)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForOrderError(err),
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

func (o *OrderController) GetByUUID(c *gin.Context) {
	uuid := c.Param("uuid")
	result, err := o.service.GetOrder().GetByUUID(c.Request.Context(), uuid)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForOrderError(err),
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

func (o *OrderController) GetOrderByUserID(c *gin.Context) {
	result, err := o.service.GetOrder().GetOrderByUserID(c.Request.Context())
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForOrderError(err),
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

func (o *OrderController) Create(c *gin.Context) {
	var (
		request dto.OrderRequest
		ctx     = c.Request.Context()
	)

	err := c.ShouldBindJSON(&request)
	if err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     c,
		})
		return
	}

	if err = validate.Struct(request); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := error2.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Err:     err,
			Code:    http.StatusUnprocessableEntity,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := o.service.GetOrder().Create(ctx, &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForOrderError(err),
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
