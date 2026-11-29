package middleware_test

import (
	"app/api/middleware"
	"app/config"
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func headersRouter() *gin.Engine {
	r := gin.New()
	r.Use(middleware.SecurityHeaders())
	r.GET("/", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	return r
}

func withProduction(t *testing.T, production bool) {
	t.Helper()

	original := config.EnvironmentVariables

	t.Cleanup(func() {
		config.EnvironmentVariables = original
	})

	config.EnvironmentVariables.Env = ""
	config.EnvironmentVariables.IsRelease = production

	if production {
		config.EnvironmentVariables.Env = "prod"
	}
}

func TestSecurityHeaders(t *testing.T) {
	withProduction(t, false)

	w := request(t, headersRouter(), http.MethodGet, "/")

	header := w.Header()

	assert.Equal(t, "nosniff", header.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", header.Get("X-Frame-Options"))
	assert.Equal(t, "no-referrer", header.Get("Referrer-Policy"))
	assert.Equal(t, "same-origin", header.Get("Cross-Origin-Opener-Policy"))
	assert.Contains(t, header.Get("Permissions-Policy"), "geolocation=()")

	csp := header.Get("Content-Security-Policy")
	assert.Contains(t, csp, "default-src 'self'")
	assert.Contains(t, csp, "frame-ancestors 'none'")
	assert.Contains(t, csp, "object-src 'none'")
	assert.Contains(t, csp, "form-action 'self'")
	assert.NotContains(t, csp, "unsafe-inline")

	// Em HTTP de desenvolvimento não há HSTS.
	assert.Empty(t, header.Get("Strict-Transport-Security"))
}

func TestSecurityHeaders_HSTSOnTLS(t *testing.T) {
	withProduction(t, false)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.TLS = &tls.ConnectionState{}

	w := httptest.NewRecorder()
	headersRouter().ServeHTTP(w, req)

	assert.NotEmpty(t, w.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeaders_HSTSInProduction(t *testing.T) {
	withProduction(t, true)

	w := request(t, headersRouter(), http.MethodGet, "/")

	assert.NotEmpty(t, w.Header().Get("Strict-Transport-Security"))
}

func TestBodyLimit(t *testing.T) {
	r := gin.New()
	r.Use(middleware.BodyLimit(10))
	r.POST("/", func(c *gin.Context) {
		_, err := c.GetRawData()
		if err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}

		c.Status(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/",
		strings.NewReader("conteúdo maior que dez bytes"),
	)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
}
