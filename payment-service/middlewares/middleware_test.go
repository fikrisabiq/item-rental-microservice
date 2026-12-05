package middlewares

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	userClients "payment-service/clients/user"
	"payment-service/config"
	"payment-service/constants"
	errConstant "payment-service/constants/error"
)

type stubUserClient struct {
	user *userClients.UserData
	err  error
}

func (s *stubUserClient) GetUserByToken(_ context.Context) (*userClients.UserData, error) {
	return s.user, s.err
}

type stubClientRegistry struct {
	user userClients.IUserClient
}

func (s *stubClientRegistry) GetUser() userClients.IUserClient { return s.user }

func signInternalHMAC(serviceName, method, path, requestAt, key string) string {
	payload := fmt.Sprintf("%s\n%s\n%s\n%s", serviceName, method, path, requestAt)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestAuthenticateInternalWithToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevKey := config.Config.InternalSignatureKey
	prevAllowed := config.Config.InternalAllowedServices
	config.Config.InternalSignatureKey = "internal-secret"
	config.Config.InternalAllowedServices = []string{"order-service"}
	t.Cleanup(func() {
		config.Config.InternalSignatureKey = prevKey
		config.Config.InternalAllowedServices = prevAllowed
	})

	router := gin.New()
	router.POST("/api/v1/payment", AuthenticateInternalWithToken(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	now := fmt.Sprintf("%d", time.Now().Unix())

	t.Run("accepts valid HMAC and bearer from allowed service", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payment", nil)
		req.Header.Set(constants.Authorization, "Bearer user-jwt")
		req.Header.Set(constants.XServiceName, "order-service")
		req.Header.Set(constants.XRequestAt, now)
		req.Header.Set(constants.XApiKey, signInternalHMAC("order-service", http.MethodPost, "/api/v1/payment", now, "internal-secret"))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
	})

	t.Run("rejects disallowed service with 403 when HMAC valid", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payment", nil)
		req.Header.Set(constants.Authorization, "Bearer user-jwt")
		req.Header.Set(constants.XServiceName, "evil-service")
		req.Header.Set(constants.XRequestAt, now)
		req.Header.Set(constants.XApiKey, signInternalHMAC("evil-service", http.MethodPost, "/api/v1/payment", now, "internal-secret"))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", w.Code)
		}
	})

	t.Run("rejects invalid HMAC with 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payment", nil)
		req.Header.Set(constants.Authorization, "Bearer user-jwt")
		req.Header.Set(constants.XServiceName, "evil-service")
		req.Header.Set(constants.XRequestAt, now)
		req.Header.Set(constants.XApiKey, "bad-signature")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})
}

func TestCheckRoleUpstreamErrorReturns503(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("upstream network error returns 503", func(t *testing.T) {
		router := gin.New()
		router.GET("/test", CheckRole([]string{constants.Customer}, &stubClientRegistry{
			user: &stubUserClient{err: errors.New("connection refused")},
		}), func(c *gin.Context) { c.Status(http.StatusOK) })

		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", w.Code)
		}
	})

	t.Run("unauthorized error returns 401", func(t *testing.T) {
		router := gin.New()
		router.GET("/test", CheckRole([]string{constants.Customer}, &stubClientRegistry{
			user: &stubUserClient{err: errConstant.ErrUnauthorized},
		}), func(c *gin.Context) { c.Status(http.StatusOK) })

		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("matching role passes", func(t *testing.T) {
		router := gin.New()
		router.GET("/test", CheckRole([]string{constants.Customer}, &stubClientRegistry{
			user: &stubUserClient{user: &userClients.UserData{UUID: uuid.New(), Role: "customer"}},
		}), func(c *gin.Context) { c.Status(http.StatusOK) })

		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
	})
}
