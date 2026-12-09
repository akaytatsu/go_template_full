package handlers_test

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/config"
	"app/entity"
	"app/mocks"
	"app/web"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func init() {
	gin.SetMode(gin.TestMode)
}

const testJWTSecret = "0123456789abcdef0123456789abcdef"

var csrfInputPattern = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

func newRenderer(t *testing.T) *web.Renderer {
	t.Helper()

	renderer, err := web.NewRenderer()
	require.NoError(t, err)

	return renderer
}

// withJWTSecret configura o segredo usado na geração de tokens.
func withJWTSecret(t *testing.T) {
	t.Helper()

	original := config.EnvironmentVariables
	t.Cleanup(func() {
		config.EnvironmentVariables = original
	})

	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret
	config.EnvironmentVariables.AppName = "Go Template"
}

func authRouter(t *testing.T, usecase *mocks.MockIUsecaseUser) *gin.Engine {
	t.Helper()

	return authRouterWithMFA(t, usecase, mocks.NewMockIUsecaseMFA(gomock.NewController(t)))
}

func authRouterWithMFA(t *testing.T, usecase *mocks.MockIUsecaseUser, mfaUsecase *mocks.MockIUsecaseMFA) *gin.Engine {
	t.Helper()

	renderer := newRenderer(t)
	h := handlers.NewAuthHandlers(usecase, mfaUsecase, renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))

	r.GET("/", h.Root)
	r.GET("/login", h.LoginPage)
	r.POST("/login", h.LoginSubmit)
	r.POST("/logout", func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 1, Email: "user@example.com"})
	}, h.Logout)

	return r
}

func perform(r *gin.Engine, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func get(t *testing.T, r *gin.Engine, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	return perform(r, req)
}

func findCookie(t *testing.T, w *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

// loginCSRF obtém o cookie e o token do formulário de login.
func loginCSRF(t *testing.T, r *gin.Engine) (*http.Cookie, string) {
	t.Helper()

	w := get(t, r, "/login")
	require.Equal(t, http.StatusOK, w.Code)

	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	matches := csrfInputPattern.FindStringSubmatch(w.Body.String())
	require.Len(t, matches, 2, "o formulário precisa do campo _csrf")

	return cookie, matches[1]
}

func postLogin(t *testing.T, r *gin.Engine, cookie *http.Cookie, values url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/login",
		strings.NewReader(values.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if cookie != nil {
		req.AddCookie(cookie)
	}

	return perform(r, req)
}

func TestLoginPage_RendersFormAndCSRF(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	r := authRouter(t, mocks.NewMockIUsecaseUser(ctrl))

	w := get(t, r, "/login")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.NotNil(t, findCookie(t, w, web.CSRFCookieName))

	body := w.Body.String()
	assert.Contains(t, body, "Entrar")
	assert.Contains(t, body, `name="_csrf"`)
	assert.Contains(t, body, `name="next"`)
	assert.Contains(t, body, `autocomplete="username"`)
	assert.Contains(t, body, `autocomplete="current-password"`)
	assert.Contains(t, body, `required`)
}

func TestLoginPage_AuthenticatedRedirects(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	renderer := newRenderer(t)
	h := handlers.NewAuthHandlers(
		mocks.NewMockIUsecaseUser(ctrl),
		mocks.NewMockIUsecaseMFA(gomock.NewController(t)),
		renderer,
	)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 1})
	})
	r.GET("/login", h.LoginPage)

	w := get(t, r, "/login?next=%2Fdashboard")

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/dashboard", w.Header().Get("Location"))
}

func TestLoginSubmit_EmptyFieldsIsBadRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// Campos vazios: o usecase não é consultado.
	r := authRouter(t, mocks.NewMockIUsecaseUser(ctrl))
	cookie, token := loginCSRF(t, r)

	w := postLogin(t, r, cookie, url.Values{
		"_csrf":    {token},
		"email":    {"   "},
		"password": {""},
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Informe e-mail e senha.")
}

// Regressão de enumeração: e-mail inexistente e senha errada devolvem a mesma
// mensagem genérica, com o e-mail preservado no formulário.
func TestLoginSubmit_InvalidCredentials(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().LoginUser("user@example.com", "errada").
		Return(nil, entity.ErrInvalidCredentials)

	r := authRouter(t, usecase)
	cookie, token := loginCSRF(t, r)

	w := postLogin(t, r, cookie, url.Values{
		"_csrf":    {token},
		"email":    {"user@example.com"},
		"password": {"errada"},
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "E-mail ou senha inválidos.")
	assert.Contains(t, body, "user@example.com")
	assert.NotContains(t, body, "record not found")
}

// Erro interno vira página 500 sem vazar a mensagem do banco/biblioteca.
func TestLoginSubmit_InternalErrorDoesNotLeak(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().LoginUser("user@example.com", "x").
		Return(nil, errors.New("boom: connection refused"))

	r := authRouter(t, usecase)
	cookie, token := loginCSRF(t, r)

	w := postLogin(t, r, cookie, url.Values{
		"_csrf":    {token},
		"email":    {"user@example.com"},
		"password": {"x"},
	})

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.NotContains(t, w.Body.String(), "boom")
	assert.NotContains(t, w.Body.String(), "connection refused")
}

// Regressão central: a senha não emite mais sessão. O sucesso grava o token
// pendente e manda para o setup (sem fator) ou para a verificação (com fator).
func TestLoginSubmit_SuccessIssuesPendingToken(t *testing.T) {
	withJWTSecret(t)

	cases := map[string]struct {
		confirmed bool
		target    string
	}{
		"sem fator": {confirmed: false, target: "/mfa/setup"},
		"com fator": {confirmed: true, target: "/mfa/verify"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			usecase := mocks.NewMockIUsecaseUser(ctrl)
			usecase.EXPECT().LoginUser("user@example.com", "senha-correta").
				Return(&entity.EntityUser{ID: 5, Name: "User", Email: "user@example.com", Active: true}, nil)

			mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
			mfaUsecase.EXPECT().MFAConfirmed(5).Return(tc.confirmed, nil)

			r := authRouterWithMFA(t, usecase, mfaUsecase)
			cookie, token := loginCSRF(t, r)

			w := postLogin(t, r, cookie, url.Values{
				"_csrf":    {token},
				"email":    {"user@example.com"},
				"password": {"senha-correta"},
			})

			require.Equal(t, http.StatusSeeOther, w.Code)
			assert.Equal(t, tc.target, w.Header().Get("Location"))

			// Nenhuma sessão de acesso antes do segundo fator: o cookie antigo
			// (se existia) é expirado, nunca emitido.
			session := findCookie(t, w, web.SessionCookieName)
			require.NotNil(t, session)
			assert.Negative(t, session.MaxAge)
			assert.Empty(t, session.Value)

			pending := findCookie(t, w, web.MFAPendingCookieName)
			require.NotNil(t, pending)
			assert.True(t, pending.HttpOnly)
			assert.Equal(t, http.SameSiteLaxMode, pending.SameSite)
			assert.Positive(t, pending.MaxAge)

			claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(pending.Value)
			require.NoError(t, err)
			assert.Equal(t, "mfa", claims.TokenType)
			assert.Equal(t, 5, claims.ID)
			assert.False(t, claims.MFAVerified)
			assert.Equal(t, "/dashboard", claims.Next)

			// Rotação de CSRF: o cookie antigo é expirado no login.
			csrf := findCookie(t, w, web.CSRFCookieName)
			require.NotNil(t, csrf)
			assert.Negative(t, csrf.MaxAge)
		})
	}
}

func TestLoginSubmit_IgnoresMaliciousNext(t *testing.T) {
	withJWTSecret(t)

	cases := []string{
		"https://evil.example/phish",
		"//evil.example",
		`/\evil.example`,
		"javascript:alert(1)",
	}

	for _, next := range cases {
		t.Run(next, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			usecase := mocks.NewMockIUsecaseUser(ctrl)
			usecase.EXPECT().LoginUser("user@example.com", "senha-correta").
				Return(&entity.EntityUser{ID: 5, Email: "user@example.com", Active: true}, nil)

			mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
			mfaUsecase.EXPECT().MFAConfirmed(5).Return(false, nil)

			r := authRouterWithMFA(t, usecase, mfaUsecase)
			cookie, token := loginCSRF(t, r)

			w := postLogin(t, r, cookie, url.Values{
				"_csrf":    {token},
				"email":    {"user@example.com"},
				"password": {"senha-correta"},
				"next":     {next},
			})

			require.Equal(t, http.StatusSeeOther, w.Code)
			assert.Equal(t, "/mfa/setup", w.Header().Get("Location"))

			pending := findCookie(t, w, web.MFAPendingCookieName)
			require.NotNil(t, pending)

			claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(pending.Value)
			require.NoError(t, err)
			assert.Equal(t, "/dashboard", claims.Next)
		})
	}
}

func TestLoginSubmit_HonorsSafeNext(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().LoginUser("user@example.com", "senha-correta").
		Return(&entity.EntityUser{ID: 5, Email: "user@example.com", Active: true}, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAConfirmed(5).Return(false, nil)

	r := authRouterWithMFA(t, usecase, mfaUsecase)
	cookie, token := loginCSRF(t, r)

	w := postLogin(t, r, cookie, url.Values{
		"_csrf":    {token},
		"email":    {"user@example.com"},
		"password": {"senha-correta"},
		"next":     {"/dashboard?tab=sessao"},
	})

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/mfa/setup", w.Header().Get("Location"))

	pending := findCookie(t, w, web.MFAPendingCookieName)
	require.NotNil(t, pending)

	claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(pending.Value)
	require.NoError(t, err)
	assert.Equal(t, "/dashboard?tab=sessao", claims.Next)
}

func TestLogout_ClearsCookiesAndSetsFlash(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	r := authRouter(t, mocks.NewMockIUsecaseUser(ctrl))
	cookie, token := loginCSRF(t, r)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/logout",
		strings.NewReader(url.Values{"_csrf": {token}}.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)

	w := perform(r, req)

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))

	session := findCookie(t, w, web.SessionCookieName)
	require.NotNil(t, session)
	assert.Negative(t, session.MaxAge)

	csrf := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, csrf)
	assert.Negative(t, csrf.MaxAge)

	for _, name := range []string{web.MFAPendingCookieName, web.WebAuthnSessionCookieName} {
		cookie := findCookie(t, w, name)
		require.NotNil(t, cookie, "logout deve limpar o cookie %s", name)
		assert.Negative(t, cookie.MaxAge)
	}

	flash := findCookie(t, w, web.FlashCookieName)
	require.NotNil(t, flash)
	assert.Positive(t, flash.MaxAge)

	// O próximo GET mostra a mensagem e consome o cookie.
	w = get(t, r, "/login", flash)
	assert.Contains(t, w.Body.String(), "Sessão encerrada.")
}

func TestRoot_RedirectsByAuthentication(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	r := authRouter(t, mocks.NewMockIUsecaseUser(ctrl))

	w := get(t, r, "/")
	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))

	r2 := gin.New()
	h := handlers.NewAuthHandlers(
		mocks.NewMockIUsecaseUser(ctrl),
		mocks.NewMockIUsecaseMFA(gomock.NewController(t)),
		newRenderer(t),
	)
	r2.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 1})
	})
	r2.GET("/", h.Root)

	w = get(t, r2, "/")
	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/dashboard", w.Header().Get("Location"))
}
