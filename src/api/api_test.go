package api_test

import (
	"app/api"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRouter monta o roteador sem banco. Nenhuma rota testada aqui consulta o
// repositório (sem cookie de sessão, LoadUser nem toca no banco).
func newRouter(t *testing.T) http.Handler {
	t.Helper()

	r, err := api.NewRouter(nil)
	require.NoError(t, err)

	return r
}

func do(t *testing.T, r http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func TestHealth(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, "/health")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "ok", w.Body.String())
	assert.Contains(t, w.Header().Get("Content-Type"), "text/plain")
}

func TestLoginPage(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, "/login")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Contains(t, w.Body.String(), "Entrar")

	// Headers de segurança em todas as respostas HTML.
	assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	assert.NotEmpty(t, w.Header().Get("Content-Security-Policy"))
}

func TestAnonymousRedirects(t *testing.T) {
	r := newRouter(t)

	cases := map[string]string{
		"/":          "/login",
		"/dashboard": "/login?next=%2Fdashboard",
	}

	for path, location := range cases {
		t.Run(path, func(t *testing.T) {
			w := do(t, r, http.MethodGet, path)

			assert.Equal(t, http.StatusSeeOther, w.Code)
			assert.Equal(t, location, w.Header().Get("Location"))
		})
	}
}

func TestStaticAssets(t *testing.T) {
	r := newRouter(t)

	w := do(t, r, http.MethodGet, "/static/css/app.css")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/css")
	assert.Equal(t, "public, max-age=3600", w.Header().Get("Cache-Control"))
	assert.NotEmpty(t, w.Body.String())

	w = do(t, r, http.MethodGet, "/static/favicon.svg")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "svg")
}

// A API JSON foi removida por completo: as rotas antigas caem no 404 HTML.
func TestRemovedRoutesReturn404HTML(t *testing.T) {
	r := newRouter(t)

	for _, path := range []string{
		"/api/login",
		"/api/user/me",
		"/api/user/list",
		"/samples/",
		"/samples/secret",
		"/routes",
	} {
		t.Run(path, func(t *testing.T) {
			w := do(t, r, http.MethodGet, path)

			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
			assert.Contains(t, w.Body.String(), "Página não encontrada")
			assert.NotContains(t, w.Body.String(), `"message"`, "não deve haver resposta JSON")
		})
	}
}

func TestMethodNotAllowed(t *testing.T) {
	w := do(t, newRouter(t), http.MethodPost, "/health")

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Contains(t, w.Body.String(), "Método não permitido")
}

func TestPostWithoutCSRFIsForbidden(t *testing.T) {
	w := do(t, newRouter(t), http.MethodPost, "/login")

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Acesso negado")
}
