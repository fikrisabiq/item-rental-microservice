package controllers

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	errWrap "user-service/common/error"
	"user-service/common/response"
	errConstant "user-service/constants/error"
	"user-service/domain/dto"
	"user-service/services"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "" || name == "-" {
			return fld.Name
		}
		return name
	})
	return v
}

type UserController struct {
	service services.IServiceRegistry
}

type IUserController interface {
	Login(*gin.Context)
	Register(*gin.Context)
	Update(*gin.Context)
	GetUserLogin(*gin.Context)
	GetUserByUUID(*gin.Context)
}

func NewUserController(service services.IServiceRegistry) IUserController {
	return &UserController{service: service}
}

func httpStatusForError(err error) int {
	switch {
	case errors.Is(err, errConstant.ErrUnauthorized),
		errors.Is(err, errConstant.ErrInvalidToken),
		errors.Is(err, errConstant.ErrPasswordIncorrect),
		errors.Is(err, errConstant.ErrInvalidCredentials):
		return http.StatusUnauthorized
	case errors.Is(err, errConstant.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, errConstant.ErrUserNotFound):
		return http.StatusNotFound
	case errors.Is(err, errConstant.ErrUsernameExist),
		errors.Is(err, errConstant.ErrEmailExist):
		return http.StatusConflict
	case errors.Is(err, errConstant.ErrTooManyRequests):
		return http.StatusTooManyRequests
	case errors.Is(err, errConstant.ErrInvalidUUID),
		errors.Is(err, errConstant.ErrPasswordDoesNotMatch),
		errors.Is(err, errConstant.ErrPasswordTooLong):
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

func (u *UserController) Login(ctx *gin.Context) {
	request := &dto.LoginRequest{}

	err := ctx.ShouldBindJSON(request)
	if err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     ctx,
		})
		return
	}

	request.Username = strings.TrimSpace(request.Username)

	err = validate.Struct(request)
	if err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errResponse := errWrap.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errResponse,
			Gin:     ctx,
		})
		return
	}

	user, err := u.service.GetUser().Login(ctx.Request.Context(), request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForError(err),
			Err:  err,
			Gin:  ctx,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code:  http.StatusOK,
		Data:  user.User,
		Token: &user.Token,
		Gin:   ctx,
	})
}

func (u *UserController) Register(ctx *gin.Context) {
	request := &dto.RegisterRequest{}

	err := ctx.ShouldBindJSON(request)
	if err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     ctx,
		})
		return
	}

	request.Name = strings.TrimSpace(request.Name)
	request.Username = strings.TrimSpace(request.Username)
	request.Email = strings.TrimSpace(request.Email)
	request.PhoneNumber = strings.TrimSpace(request.PhoneNumber)

	err = validate.Struct(request)
	if err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errResponse := errWrap.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errResponse,
			Gin:     ctx,
		})
		return
	}

	user, err := u.service.GetUser().Register(ctx.Request.Context(), request)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForError(err),
			Err:  err,
			Gin:  ctx,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusCreated,
		Data: user.User,
		Gin:  ctx,
	})
}

func (u *UserController) Update(ctx *gin.Context) {
	request := &dto.UpdateRequest{}
	uuid := ctx.Param("uuid")

	err := ctx.ShouldBindJSON(request)
	if err != nil {
		errMessage := http.StatusText(http.StatusBadRequest)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusBadRequest,
			Err:     err,
			Message: &errMessage,
			Gin:     ctx,
		})
		return
	}

	request.Name = strings.TrimSpace(request.Name)
	request.Username = strings.TrimSpace(request.Username)
	request.Email = strings.TrimSpace(request.Email)
	request.PhoneNumber = strings.TrimSpace(request.PhoneNumber)

	err = validate.Struct(request)
	if err != nil {
		errMessage := http.StatusText(http.StatusUnprocessableEntity)
		errResponse := errWrap.ErrValidationResponse(err)
		response.HttpResponse(response.ParamHTTPResp{
			Code:    http.StatusUnprocessableEntity,
			Err:     err,
			Message: &errMessage,
			Data:    errResponse,
			Gin:     ctx,
		})
		return
	}

	user, err := u.service.GetUser().Update(ctx.Request.Context(), request, uuid)
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForError(err),
			Err:  err,
			Gin:  ctx,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: user,
		Gin:  ctx,
	})
}

func (u *UserController) GetUserLogin(ctx *gin.Context) {
	user, err := u.service.GetUser().GetUserLogin(ctx.Request.Context())
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForError(err),
			Err:  err,
			Gin:  ctx,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: user,
		Gin:  ctx,
	})
}

func (u *UserController) GetUserByUUID(ctx *gin.Context) {
	user, err := u.service.GetUser().GetUserByUUID(ctx.Request.Context(), ctx.Param("uuid"))
	if err != nil {
		response.HttpResponse(response.ParamHTTPResp{
			Code: httpStatusForError(err),
			Err:  err,
			Gin:  ctx,
		})
		return
	}

	response.HttpResponse(response.ParamHTTPResp{
		Code: http.StatusOK,
		Data: user,
		Gin:  ctx,
	})
}
