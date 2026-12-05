package response

import (
	"net/http"
	"payment-service/constants"
	errConstant "payment-service/constants/error"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type ParamHTTPResp struct {
	Code    int
	Err     error
	Message *string
	Gin     *gin.Context
	Data    any
}

func HttpResponse(param ParamHTTPResp) {
	if param.Err == nil {
		message := http.StatusText(param.Code)
		if param.Message != nil {
			message = *param.Message
		} else if message == "" {
			message = http.StatusText(http.StatusOK)
		}
		param.Gin.JSON(param.Code, Response{
			Status:  constants.Success,
			Message: message,
			Data:    param.Data,
		})
		return
	}

	message := errConstant.ErrInternalServerError.Error()
	if param.Message != nil {
		message = *param.Message
	} else if errConstant.ErrMapping(param.Err) {
		message = param.Err.Error()
	}

	param.Gin.JSON(param.Code, Response{
		Status:  constants.Error,
		Message: message,
		Data:    param.Data,
	})
}
