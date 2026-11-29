package middleware_test

import (
	"app/api/middleware"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func postLogin(t *testing.T, r *gin.Engine, remoteAddr string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/login", nil)
	req.RemoteAddr = remoteAddr

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func newLoginRouter(limiter *middleware.LoginRateLimiter) *gin.Engine {
	r := gin.New()
	r.POST("/login", limiter.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	return r
}

// Regressão: /api/login não tinha throttling, então dava para testar senhas
// indefinidamente.
func TestLoginRateLimiter_BlocksAfterLimit(t *testing.T) {
	r := newLoginRouter(middleware.NewLoginRateLimiter(2, time.Minute))

	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.10:1234").Code)
	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.10:1235").Code)

	blocked := postLogin(t, r, "192.0.2.10:1236")
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.NotEmpty(t, blocked.Header().Get("Retry-After"))
}

func TestLoginRateLimiter_CountsPerIP(t *testing.T) {
	r := newLoginRouter(middleware.NewLoginRateLimiter(1, time.Minute))

	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.20:1234").Code)
	assert.Equal(t, http.StatusTooManyRequests, postLogin(t, r, "192.0.2.20:1235").Code)

	// Outro IP tem orçamento próprio.
	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.21:1234").Code)
}

func TestLoginRateLimiter_WindowExpires(t *testing.T) {
	r := newLoginRouter(middleware.NewLoginRateLimiter(1, time.Nanosecond))

	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.30:1234").Code)
	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.30:1235").Code,
		"janela expirada deve liberar novas tentativas")
}
