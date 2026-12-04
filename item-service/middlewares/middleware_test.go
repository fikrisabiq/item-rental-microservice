package middlewares

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"item-service/config"
	"item-service/constants"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func signInternal(serviceName, method, path, requestAt, secret string) string {
	payload := fmt.Sprintf("%s\n%s\n%s\n%s", serviceName, method, path, requestAt)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestAuthenticateInternal(t *testing.T) {
	gin.SetMode(gin.TestMode)

	origCfg := config.Config
	t.Cleanup(func() { config.Config = origCfg })

	config.Config.SignatureKey = "public-shared-key"
	config.Config.InternalSignatureKey = "internal-secret-key"
	config.Config.InternalAllowedServices = []string{"order-service"}

	router := gin.New()
	router.PATCH("/api/v1/item/stock", AuthenticateInternal(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	nowStr := fmt.Sprintf("%d", time.Now().Unix())

	t.Run("accepts valid internal HMAC from allowed service", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/item/stock", nil)
		req.Header.Set(constants.XServiceName, "order-service")
		req.Header.Set(constants.XRequestAt, nowStr)
		req.Header.Set(constants.XApiKey, signInternal("order-service", http.MethodPatch, "/api/v1/item/stock", nowStr, "internal-secret-key"))

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
	})

	t.Run("rejects public SHA256 signatureKey", func(t *testing.T) {
		sum := sha256.Sum256([]byte(fmt.Sprintf("order-service:%s:%s", "public-shared-key", nowStr)))
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/item/stock", nil)
		req.Header.Set(constants.XServiceName, "order-service")
		req.Header.Set(constants.XRequestAt, nowStr)
		req.Header.Set(constants.XApiKey, hex.EncodeToString(sum[:]))

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", w.Code)
		}
	})

	t.Run("rejects disallowed service name with 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/item/stock", nil)
		req.Header.Set(constants.XServiceName, "frontend-web")
		req.Header.Set(constants.XRequestAt, nowStr)
		req.Header.Set(constants.XApiKey, signInternal("frontend-web", http.MethodPatch, "/api/v1/item/stock", nowStr, "internal-secret-key"))

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
	})

	t.Run("rejects signature replayed from different method or path", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/item/stock", nil)
		req.Header.Set(constants.XServiceName, "order-service")
		req.Header.Set(constants.XRequestAt, nowStr)
		req.Header.Set(constants.XApiKey, signInternal("order-service", http.MethodGet, "/api/v1/item", nowStr, "internal-secret-key"))

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", w.Code)
		}
	})

	t.Run("fails closed when internalSignatureKey is empty", func(t *testing.T) {
		config.Config.InternalSignatureKey = ""
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/item/stock", nil)
		req.Header.Set(constants.XServiceName, "order-service")
		req.Header.Set(constants.XRequestAt, nowStr)
		req.Header.Set(constants.XApiKey, signInternal("order-service", http.MethodPatch, "/api/v1/item/stock", nowStr, ""))

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", w.Code)
		}
	})
}
