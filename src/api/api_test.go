package api_test

import (
	"app/api"
	"app/web"
	"bytes"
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
		"/":                 "/login",
		"/dashboard":        "/login?next=%2Fdashboard",
		"/admin/users":      "/login?next=%2Fadmin%2Fusers",
		"/admin/users/1":    "/login?next=%2Fadmin%2Fusers%2F1",
		"/account/password": "/login?next=%2Faccount%2Fpassword",
	}

	for path, location := range cases {
		t.Run(path, func(t *testing.T) {
			w := do(t, r, http.MethodGet, path)

			assert.Equal(t, http.StatusSeeOther, w.Code)
			assert.Equal(t, location, w.Header().Get("Location"))
		})
	}
}

// staticURL monta a URL canônica de um asset. O hash nunca é hardcoded: ele é
// derivado do conteúdo embutido e muda junto com os arquivos.
func staticURL(t *testing.T, name string) string {
	t.Helper()

	version, err := web.StaticVersion()
	require.NoError(t, err)

	return "/static/" + version + "/" + name
}

func TestStaticAssets(t *testing.T) {
	r := newRouter(t)

	w := do(t, r, http.MethodGet, staticURL(t, "css/app.css"))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/css")
	assert.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	assert.NotEmpty(t, w.Body.String())

	w = do(t, r, http.MethodGet, staticURL(t, "favicon.svg"))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "svg")
	assert.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
}

func TestStaticFontContentTypeAndMagic(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, staticURL(t, "fonts/inter-400.woff2"))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "font/woff2", w.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	assert.True(t, bytes.HasPrefix(w.Body.Bytes(), []byte("wOF2")))
}

func TestStaticHead(t *testing.T) {
	w := do(t, newRouter(t), http.MethodHead, staticURL(t, "css/app.css"))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Header().Get("Content-Type"))
	assert.NotEmpty(t, w.Header().Get("Content-Length"))
	assert.Empty(t, w.Body.String())
}

// Uma página de um deploy anterior pede o hash antigo; a réplica nova
// redireciona para o hash atual em vez de quebrar o carregamento.
func TestStaticUnknownHashRedirectsToCurrent(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, "/static/0000000000000000/css/app.css")

	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, staticURL(t, "css/app.css"), w.Header().Get("Location"))
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

func TestStaticUnknownHashMissingFileIsPlain404(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, "/static/0000000000000000/css/nao-existe.css")

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/plain")
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.NotContains(t, w.Body.String(), "Página não encontrada")
}

func TestStaticUnversionedPathIsNotFound(t *testing.T) {
	r := newRouter(t)

	w := do(t, r, http.MethodGet, "/static/css/app.css")
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Um único segmento após /static/ cai no redirect de barra final do Gin
	// (301) antes de chegar ao handler; o destino também não é um asset.
	w = do(t, r, http.MethodGet, "/static/favicon.svg")
	assert.Equal(t, http.StatusMovedPermanently, w.Code)
	assert.Equal(t, "/static/favicon.svg/", w.Header().Get("Location"))

	w = do(t, r, http.MethodGet, "/static/favicon.svg/")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestStaticDirectoriesAreNotFound(t *testing.T) {
	r := newRouter(t)

	for _, name := range []string{"", ".", "css", "fonts"} {
		t.Run(name, func(t *testing.T) {
			w := do(t, r, http.MethodGet, staticURL(t, name))
			assert.Equal(t, http.StatusNotFound, w.Code)
		})
	}
}

func TestStaticRejectsTraversal(t *testing.T) {
	version, err := web.StaticVersion()
	require.NoError(t, err)

	r := newRouter(t)

	for _, requestPath := range []string{
		"/static/" + version + "/../embed.go",
		"/static/" + version + "/css/%2e%2e/%2e%2e/embed.go",
		"/static/" + version + "//etc/passwd",
	} {
		t.Run(requestPath, func(t *testing.T) {
			w := do(t, r, http.MethodGet, requestPath)
			assert.Equal(t, http.StatusNotFound, w.Code)
		})
	}
}

func TestLoginPageUsesVersionedAssets(t *testing.T) {
	body := do(t, newRouter(t), http.MethodGet, "/login").Body.String()

	assert.Contains(t, body, staticURL(t, "css/app.css"))
	assert.Contains(t, body, staticURL(t, "js/webauthn.js"))
	assert.Contains(t, body, staticURL(t, "favicon.svg"))
	assert.Contains(t, body, staticURL(t, "fonts/inter-400.woff2"))
	assert.NotContains(t, body, "?v=")
	assert.NotContains(t, body, "ZgotmplZ")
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

func TestWebAuthnScriptIsServed(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, staticURL(t, "js/webauthn.js"))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "javascript")
	assert.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Body.String(), "navigator.credentials")
}

func TestLocalTimeScriptIsServed(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, staticURL(t, "js/local-time.js"))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "javascript")
	assert.Equal(t, "public, max-age=31536000, immutable", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Body.String(), "Intl.DateTimeFormat")
}

func TestMFARoutesRequireStage(t *testing.T) {
	r := newRouter(t)

	for _, path := range []string{"/mfa/setup", "/mfa/verify", "/mfa/totp/setup"} {
		t.Run(path, func(t *testing.T) {
			w := do(t, r, http.MethodGet, path)

			assert.Equal(t, http.StatusSeeOther, w.Code)
			assert.Equal(t, "/login", w.Header().Get("Location"))
		})
	}
}

// Os endpoints WebAuthn são a exceção JSON: sem CSRF, a falha também é JSON.
func TestWebAuthnBeginWithoutCSRFIsJSONForbidden(t *testing.T) {
	w := do(t, newRouter(t), http.MethodPost, "/webauthn/login/begin")

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"error":"Acesso negado."}`, w.Body.String())
}

func TestLoginPageShowsWebAuthnButton(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, "/login")

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "Entrar com passkey")
	assert.Contains(t, body, `id="webauthn-login"`)
	assert.Contains(t, body, `name="csrf-token"`)
}

func TestAccountLinksRenderInvalidStateWithoutDatabase(t *testing.T) {
	r := newRouter(t)

	for _, path := range []string{"/activate", "/reset-password"} {
		t.Run(path, func(t *testing.T) {
			w := do(t, r, http.MethodGet, path)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "Link inválido")
			assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			assert.Equal(t, "no-referrer", w.Header().Get("Referrer-Policy"))
		})
	}
}

func TestAccountLinkPostsRequireCSRF(t *testing.T) {
	r := newRouter(t)

	for _, path := range []string{"/activate", "/reset-password"} {
		t.Run(path, func(t *testing.T) {
			w := do(t, r, http.MethodPost, path)

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Contains(t, w.Body.String(), "Acesso negado")
		})
	}
}

func TestPasswordChangeRequiresThePendingFlow(t *testing.T) {
	w := do(t, newRouter(t), http.MethodGet, "/password/change")

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))
}
