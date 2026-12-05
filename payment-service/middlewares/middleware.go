package middlewares

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/didip/tollbooth"
	"github.com/didip/tollbooth/limiter"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"payment-service/clients"
	"payment-service/common/response"
	"payment-service/config"
	"payment-service/constants"
	errConstant "payment-service/constants/error"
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
		// Do not throttle Midtrans server-to-server payment webhook callbacks.
		if c.Request.URL.Path == "/api/v1/payment/webhook" {
			c.Next()
			return
		}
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
	parts := strings.SplitN(strings.TrimSpace(token), " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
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

	if apiKey == "" || requestAt == "" || serviceName == "" || signatureKey == "" || strings.Contains(serviceName, ":") {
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

func isAllowedInternalService(serviceName string) bool {
	allowed := config.Config.InternalAllowedServices
	if len(allowed) == 0 {
		allowed = []string{"order-service"}
	}
	for _, svc := range allowed {
		if strings.EqualFold(strings.TrimSpace(svc), serviceName) {
			return true
		}
	}
	return false
}

func validateInternalAPIKey(c *gin.Context) error {
	apiKey := strings.TrimSpace(c.GetHeader(constants.XApiKey))
	requestAt := strings.TrimSpace(c.GetHeader(constants.XRequestAt))
	serviceName := strings.TrimSpace(c.GetHeader(constants.XServiceName))
	internalKey := config.Config.InternalSignatureKey

	if internalKey == "" || apiKey == "" || requestAt == "" || serviceName == "" {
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

	payload := fmt.Sprintf("%s\n%s\n%s\n%s", serviceName, c.Request.Method, c.Request.URL.Path, requestAt)
	mac := hmac.New(sha256.New, []byte(internalKey))
	mac.Write([]byte(payload))
	expected := hex.EncodeToString(mac.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(apiKey), []byte(expected)) != 1 {
		return errConstant.ErrUnauthorized
	}
	if !isAllowedInternalService(serviceName) {
		return errConstant.ErrForbidden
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
		ctx := context.WithValue(c.Request.Context(), constants.User, user)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func AuthenticateInternalWithToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader(constants.Authorization)
		if token == "" {
			responseUnauthorized(c, errConstant.ErrUnauthorized.Error())
			return
		}

		if err := validateInternalAPIKey(c); err != nil {
			if errors.Is(err, errConstant.ErrForbidden) {
				responseForbidden(c, err.Error())
				return
			}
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

func Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader(constants.Authorization)
		if token == "" {
			responseUnauthorized(c, errConstant.ErrUnauthorized.Error())
			return
		}

		if err := validateAPIKey(c); err != nil {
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
