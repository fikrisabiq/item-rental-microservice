package middlewares

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
	"user-service/common/response"
	"user-service/config"
	"user-service/constants"
	errConstant "user-service/constants/error"
	services "user-service/services/user"

	"github.com/didip/tollbooth"
	"github.com/didip/tollbooth/limiter"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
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

func validateBearerToken(c *gin.Context, token string) error {
	if config.Config.JwtSecretKey == "" {
		return errConstant.ErrUnauthorized
	}

	tokenString := extractBearerToken(token)
	if tokenString == "" {
		return errConstant.ErrUnauthorized
	}

	claims := &services.Claims{}
	tokenJwt, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, errConstant.ErrInvalidToken
			}
			return []byte(config.Config.JwtSecretKey), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)

	if err != nil || !tokenJwt.Valid || claims.User == nil {
		return errConstant.ErrUnauthorized
	}

	reqCtx := context.WithValue(c.Request.Context(), constants.UserLogin, claims.User)
	reqCtx = context.WithValue(reqCtx, constants.Token, tokenString)
	c.Request = c.Request.WithContext(reqCtx)
	c.Set(constants.Token, tokenString)
	return nil
}

func Authentication() gin.HandlerFunc {
	return func(c *gin.Context) {
		var err error
		token := c.GetHeader(constants.Authorization)
		if token == "" {
			responseUnauthorized(c, errConstant.ErrUnauthorized.Error())
			return
		}

		err = validateBearerToken(c, token)
		if err != nil {
			responseUnauthorized(c, err.Error())
			return
		}

		err = validateAPIKey(c)
		if err != nil {
			responseUnauthorized(c, err.Error())
			return
		}

		c.Next()
	}
}
