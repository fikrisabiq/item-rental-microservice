package controllers

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	errValidation "payment-service/common/error"
	"payment-service/common/response"
	errConstant "payment-service/constants/error"
	errPayment "payment-service/constants/error/payment"
	"payment-service/domain/dto"
	"payment-service/services"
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

type PaymentController struct {
	service services.IServiceRegistry
}

type IPaymentController interface {
	GetAllWithPagination(*gin.Context)
	GetByUUID(*gin.Context)
	Create(*gin.Context)
	Webhook(*gin.Context)
}

func NewPaymentController(service services.IServiceRegistry) IPaymentController {
	return &PaymentController{service: service}
}

func httpStatusForPaymentError(err error) int {
	switch {
	case errors.Is(err, errConstant.ErrUnauthorized),
		errors.Is(err, errConstant.ErrInvalidToken),
		errors.Is(err, errPayment.ErrInvalidSignature):
		return http.StatusUnauthorized
	case errors.Is(err, errConstant.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, errPayment.ErrPaymentNotFound):
		return http.StatusNotFound
	case errors.Is(err, errPayment.ErrPaymentAlreadyExists):
		return http.StatusConflict
	case errors.Is(err, errConstant.ErrTooManyRequests):
		return http.StatusTooManyRequests
	case errors.Is(err, errConstant.ErrInvalidUUID),
		errors.Is(err, errPayment.ErrExpireAtInvalid),
		errors.Is(err, errPayment.ErrInvalidPaymentStatus),
		errors.Is(err, errPayment.ErrAmountMismatch):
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

func (p *PaymentController) GetAllWithPagination(c *gin.Context) {
	var param dto.PaymentRequestParam
	err := c.ShouldBindQuery(&param)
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

	if err = validate.Struct(param); err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Err:     err,
			Code:    http.StatusUnprocessableEntity,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := p.service.GetPayment().GetAllWithPagination(c.Request.Context(), &param)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForPaymentError(err),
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

func (p *PaymentController) GetByUUID(c *gin.Context) {
	uuid := c.Param("uuid")
	result, err := p.service.GetPayment().GetByUUID(c.Request.Context(), uuid)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForPaymentError(err),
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

func (p *PaymentController) Create(c *gin.Context) {
	var request dto.PaymentRequest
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
		errorResponse := errValidation.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Err:     err,
			Code:    http.StatusUnprocessableEntity,
			Message: &errMessage,
			Data:    errorResponse,
			Gin:     c,
		})
		return
	}

	result, err := p.service.GetPayment().Create(c.Request.Context(), &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForPaymentError(err),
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

func (p *PaymentController) Webhook(c *gin.Context) {
	var request dto.Webhook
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

	err = p.service.GetPayment().Webhook(c.Request.Context(), &request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForPaymentError(err),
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
