package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"user-service/config"
	"user-service/domain/dto"
	services "user-service/services/user"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestValidateBearerTokenHardening(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevSecret := config.Config.JwtSecretKey
	config.Config.JwtSecretKey = "test-jwt-secret"
	t.Cleanup(func() { config.Config.JwtSecretKey = prevSecret })

	user := &dto.UserResponse{UUID: uuid.New(), Role: "customer"}

	makeCtx := func() *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/auth/user", nil)
		return c
	}

	t.Run("accepts valid HS256 token with exp", func(t *testing.T) {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &services.Claims{
			User: user,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		}).SignedString([]byte(config.Config.JwtSecretKey))
		if err != nil {
			t.Fatalf("sign token: %v", err)
		}
		if err := validateBearerToken(makeCtx(), "Bearer "+tok); err != nil {
			t.Fatalf("expected valid HS256 token to succeed, got %v", err)
		}
	})

	t.Run("rejects token missing exp claim", func(t *testing.T) {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &services.Claims{
			User: user,
		}).SignedString([]byte(config.Config.JwtSecretKey))
		if err != nil {
			t.Fatalf("sign token: %v", err)
		}
		if err := validateBearerToken(makeCtx(), "Bearer "+tok); err == nil {
			t.Fatal("expected token without exp claim to be rejected")
		}
	})

	t.Run("rejects HS512 algorithm", func(t *testing.T) {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS512, &services.Claims{
			User: user,
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		}).SignedString([]byte(config.Config.JwtSecretKey))
		if err != nil {
			t.Fatalf("sign token: %v", err)
		}
		if err := validateBearerToken(makeCtx(), "Bearer "+tok); err == nil {
			t.Fatal("expected HS512 token to be rejected when pinned to HS256")
		}
	})
}
