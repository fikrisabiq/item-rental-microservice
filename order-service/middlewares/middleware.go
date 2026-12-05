package middlewares

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"order-service/clients"
	"order-service/common/response"
	"order-service/config"
	"order-service/constants"
	errConstant "order-service/constants/error"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/didip/tollbooth"
	"github.com/didip/tollbooth/limiter"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

const apiKeyTimestampSkew = 5 * time.Minute

func HandlePanic() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				if r == http.ErrAbortHandler {
					panic(r)
				}
				logrus.Errorf("Recovered from panic: %v\n%s", r, debug.Stack())
				if !c.Writer.Written() {
					c.JSON(http.StatusInternalServerError, response.Response{
						Status:  constants.Error,
						Message: errConstant.ErrInternalServerError.Error(),
					})
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}

func MaxBodySize(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

func RateLimiter(lmt *limiter.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := tollbooth.LimitByKeys(lmt, []string{c.ClientIP()}); err != nil {
			c.JSON(http.StatusTooManyRequests, response.Response{
				Status:  constants.Error,
				Message: errConstant.ErrTooManyRequests.Error(),
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

func extractBearerToken(token string) string {
	arrayToken := strings.SplitN(strings.TrimSpace(token), " ", 2)
	if len(arrayToken) == 2 && strings.EqualFold(arrayToken[0], "Bearer") {
		return strings.TrimSpace(arrayToken[1])
	}
	return ""
}

func responseUnauthorized(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, response.Response{
		Status:  constants.Error,
		Message: message,
	})
}

func responseForbidden(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusForbidden, response.Response{
		Status:  constants.Error,
		Message: message,
	})
}

func validateAPIKey(c *gin.Context) error {
	apiKey := strings.TrimSpace(c.GetHeader(constants.XApiKey))
	requestAt := strings.TrimSpace(c.GetHeader(constants.XRequestAt))
	serviceName := strings.TrimSpace(c.GetHeader(constants.XServiceName))
	signatureKey := config.Config.SignatureKey

	if signatureKey == "" || apiKey == "" || requestAt == "" || serviceName == "" || strings.Contains(serviceName, ":") {
		return errConstant.ErrUnauthorized
	}

	reqUnix, err := strconv.ParseInt(requestAt, 10, 64)
	if err != nil {
		return errConstant.ErrUnauthorized
	}
	reqTime := time.Unix(reqUnix, 0)
	if diff := time.Since(reqTime); diff > apiKeyTimestampSkew || diff < -apiKeyTimestampSkew {
		return errConstant.ErrUnauthorized
	}

	validateKey := fmt.Sprintf("%s:%s:%s", serviceName, signatureKey, requestAt)
	hash := sha256.New()
	hash.Write([]byte(validateKey))
	resultHash := hex.EncodeToString(hash.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(strings.ToLower(apiKey)), []byte(resultHash)) != 1 {
		return errConstant.ErrUnauthorized
	}
	return nil
}

func contains(roles []string, role string) bool {
	for _, r := range roles {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

func CheckRole(roles []string, client clients.IClientRegistry) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := client.GetUser().GetUserByToken(c.Request.Context())
		if err != nil {
			if errors.Is(err, errConstant.ErrUnauthorized) {
				responseUnauthorized(c, errConstant.ErrUnauthorized.Error())
				return
			}
			logrus.Errorf("user-service authentication lookup failed: %v", err)
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, response.Response{
				Status:  constants.Error,
				Message: errConstant.ErrInternalServerError.Error(),
			})
			return
		}

		if !contains(roles, user.Role) {
			responseForbidden(c, errConstant.ErrForbidden.Error())
			return
		}
		userLogin := c.Request.WithContext(context.WithValue(c.Request.Context(), constants.User, user))
		c.Request = userLogin
		c.Next()
	}
}

func Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		var err error
		token := c.GetHeader(constants.Authorization)
		if token == "" {
			responseUnauthorized(c, errConstant.ErrUnauthorized.Error())
			return
		}

		err = validateAPIKey(c)
		if err != nil {
			responseUnauthorized(c, err.Error())
			return
		}

		tokenString := extractBearerToken(token)
		if tokenString == "" {
			responseUnauthorized(c, errConstant.ErrInvalidToken.Error())
			return
		}

		tokenUser := c.Request.WithContext(context.WithValue(c.Request.Context(), constants.Token, tokenString))
		c.Request = tokenUser
		c.Next()
	}
}
