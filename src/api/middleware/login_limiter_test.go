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

func newLoginRouter(t *testing.T, limiter *middleware.LoginRateLimiter) *gin.Engine {
	t.Helper()

	r := gin.New()
	// Mesmo padrão do router real: sem proxies confiáveis, ClientIP() usa o
	// endereço da conexão.
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}

	r.POST("/login", limiter.Middleware(newRenderer(t)), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	return r
}

// Regressão: o login não tinha throttling, então dava para testar senhas
// indefinidamente.
func TestLoginRateLimiter_BlocksAfterLimit(t *testing.T) {
	r := newLoginRouter(t, middleware.NewLoginRateLimiter(2, time.Minute))

	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.10:1234").Code)
	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.10:1235").Code)

	blocked := postLogin(t, r, "192.0.2.10:1236")
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.NotEmpty(t, blocked.Header().Get("Retry-After"))
	assert.Equal(t, "text/html; charset=utf-8", blocked.Header().Get("Content-Type"))
	assert.Contains(t, blocked.Body.String(), "Muitas tentativas")
}

func TestLoginRateLimiter_CountsPerIP(t *testing.T) {
	r := newLoginRouter(t, middleware.NewLoginRateLimiter(1, time.Minute))

	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.20:1234").Code)
	assert.Equal(t, http.StatusTooManyRequests, postLogin(t, r, "192.0.2.20:1235").Code)

	// Outro IP tem orçamento próprio.
	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.21:1234").Code)
}

func TestLoginRateLimiter_WindowExpires(t *testing.T) {
	r := newLoginRouter(t, middleware.NewLoginRateLimiter(1, time.Nanosecond))

	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.30:1234").Code)
	assert.Equal(t, http.StatusOK, postLogin(t, r, "192.0.2.30:1235").Code,
		"janela expirada deve liberar novas tentativas")
}

func TestLoginRateLimiterJSON_BlocksAfterLimit(t *testing.T) {
	limiter := middleware.NewLoginRateLimiter(1, time.Minute)

	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	r.POST("/begin", limiter.MiddlewareJSON("webauthn"), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/begin", nil)
		req.RemoteAddr = "192.0.2.60:1234"

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		return w
	}

	assert.Equal(t, http.StatusOK, post().Code)

	blocked := post()
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.NotEmpty(t, blocked.Header().Get("Retry-After"))
	assert.Equal(t, "application/json; charset=utf-8", blocked.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"error":"Muitas tentativas. Aguarde um instante."}`, blocked.Body.String())
}

// X-Forwarded-For não é confiável por padrão: trocar o header não cria um novo
// orçamento para o mesmo IP de conexão.
func TestLoginRateLimiter_IgnoresForwardedForByDefault(t *testing.T) {
	r := newLoginRouter(t, middleware.NewLoginRateLimiter(1, time.Minute))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/login", nil)
	req.RemoteAddr = "192.0.2.40:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/login", nil)
	req.RemoteAddr = "192.0.2.40:1235"
	req.Header.Set("X-Forwarded-For", "198.51.100.7")

	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
}
