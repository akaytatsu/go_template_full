package web_test

import (
	"app/entity"
	"app/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRenderer(t *testing.T) *web.Renderer {
	t.Helper()

	renderer, err := web.NewRenderer()
	require.NoError(t, err)

	return renderer
}

func TestNewRenderer(t *testing.T) {
	assert.NotNil(t, newRenderer(t))
}

func TestRender_LoginPage(t *testing.T) {
	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusOK, "login", web.PageData{
		Title:   "Entrar",
		AppName: "Go Template",
		CSRF:    "token-csrf",
		Next:    "/dashboard",
	})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))

	body := w.Body.String()
	assert.Contains(t, body, "Entrar")
	assert.Contains(t, body, "Use suas credenciais")
	assert.Contains(t, body, `name="_csrf"`)
	assert.Contains(t, body, "token-csrf")
	assert.Contains(t, body, `name="next"`)
}

func TestRender_LoginPageShowsErrorAndPreservesEmail(t *testing.T) {
	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusUnauthorized, "login", web.PageData{
		Title: "Entrar",
		CSRF:  "tok",
		Next:  "/dashboard",
		Email: "user@example.com",
		Error: "E-mail ou senha inválidos.",
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), `role="alert"`)
	assert.Contains(t, w.Body.String(), "E-mail ou senha inválidos.")
	assert.Contains(t, w.Body.String(), "user@example.com")
}

func TestRender_DashboardEscapesUserData(t *testing.T) {
	w := httptest.NewRecorder()

	view := web.NewUserView(entity.EntityUser{
		ID:        1,
		Name:      `Ana <script>alert("xss")</script>`,
		Email:     `ana"><script>alert(1)</script>@example.com`,
		CreatedAt: time.Date(2024, 5, 2, 10, 30, 0, 0, time.UTC),
	})

	newRenderer(t).Render(w, http.StatusOK, "dashboard", web.PageData{
		Title: "Painel",
		User:  &view,
		CSRF:  "tok",
	})

	body := w.Body.String()

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, body, "Olá,")
	assert.Contains(t, body, "02/05/2024")
	assert.NotContains(t, body, "<script>alert")
	assert.Contains(t, body, "&lt;script&gt;")
}

// O hash bcrypt nunca pode chegar ao template, nem por engano.
func TestRender_DashboardNeverIncludesPasswordHash(t *testing.T) {
	w := httptest.NewRecorder()

	view := web.NewUserView(entity.EntityUser{
		ID:       1,
		Name:     "Ana",
		Email:    "ana@example.com",
		Password: "HASH-BCRYPT-SECRETO",
	})

	newRenderer(t).Render(w, http.StatusOK, "dashboard", web.PageData{
		Title: "Painel",
		User:  &view,
		CSRF:  "tok",
	})

	assert.NotContains(t, w.Body.String(), "HASH-BCRYPT-SECRETO")
}

func TestRenderError(t *testing.T) {
	cases := map[int]string{
		http.StatusBadRequest:          "Requisição inválida",
		http.StatusForbidden:           "Acesso negado",
		http.StatusNotFound:            "Página não encontrada",
		http.StatusMethodNotAllowed:    "Método não permitido",
		http.StatusTooManyRequests:     "Muitas tentativas",
		http.StatusInternalServerError: "Erro interno",
	}

	for status, title := range cases {
		t.Run(title, func(t *testing.T) {
			w := httptest.NewRecorder()

			newRenderer(t).RenderError(w, status)

			assert.Equal(t, status, w.Code)
			assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
			assert.Contains(t, w.Body.String(), title)
			assert.Contains(t, w.Body.String(), "/dashboard")
			assert.Contains(t, w.Body.String(), "/login")
		})
	}
}

func TestSafeNext(t *testing.T) {
	cases := map[string]string{
		"vazio":             "",
		"absoluta https":    "https://evil.example",
		"absoluta http":     "http://evil.example/x",
		"protocol relative": "//evil.example",
		"barra invertida":   `/\evil.example`,
		"javascript":        "javascript:alert(1)",
		"data":              "data:text/html,<script>alert(1)</script>",
		"sem barra inicial": "dashboard",
		"crlf":              "/x\r\nSet-Cookie: evil=1",
		"crlf percent":      "/x%0d%0aSet-Cookie:evil=1",
		"barras percent":    "/%2f%2fevil.example",
		"barra invertida %": "/%5cevil.example",
		"nul":               "/x\x00y",
	}

	fallback := "/dashboard"

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, fallback, web.SafeNext(raw, fallback))
		})
	}
}

func TestSafeNextAllowsRelativePaths(t *testing.T) {
	for _, raw := range []string{
		"/dashboard",
		"/dashboard?tab=perfil",
		"/dashboard#sessao",
		"/login?next=%2Fdashboard",
	} {
		t.Run(raw, func(t *testing.T) {
			assert.Equal(t, raw, web.SafeNext(raw, "/dashboard"))
		})
	}
}

func TestSafeNextUsesDefaultFallback(t *testing.T) {
	assert.Equal(t, "/dashboard", web.SafeNext("https://evil", ""))
}

func TestInitials(t *testing.T) {
	assert.Equal(t, "AF", web.Initials("Ana Freitas"))
	assert.Equal(t, "A", web.Initials("Ana"))
	assert.Equal(t, "AM", web.Initials("Ana Maria Freitas"))
	assert.Equal(t, "?", web.Initials(""))
	assert.Equal(t, "?", web.Initials("   "))
}

func TestStaticFS(t *testing.T) {
	staticFS, err := web.StaticFS()
	require.NoError(t, err)

	css, err := staticFS.Open("css/app.css")
	require.NoError(t, err)
	defer func() { assert.NoError(t, css.Close()) }()

	favicon, err := staticFS.Open("favicon.svg")
	require.NoError(t, err)
	defer func() { assert.NoError(t, favicon.Close()) }()

	info, err := css.Stat()
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(info.Name(), "app.css"))
}
