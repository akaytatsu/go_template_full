package middleware_test

import (
	"app/api/middleware"
	"app/web"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func csrfRouter(t *testing.T) *gin.Engine {
	t.Helper()

	r := gin.New()
	r.Use(middleware.CSRF(newRenderer(t)))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/submit", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	return r
}

// csrfPair faz o GET inicial e devolve o cookie e o token do formulário.
func csrfPair(t *testing.T, r *gin.Engine) (*http.Cookie, string) {
	t.Helper()

	w := request(t, r, http.MethodGet, "/form")

	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	token := w.Body.String()
	require.NotEmpty(t, token)

	return cookie, token
}

func postForm(t *testing.T, r *gin.Engine, cookie *http.Cookie, values url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/submit",
		strings.NewReader(values.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if cookie != nil {
		req.AddCookie(cookie)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func TestCSRF_SafeRequestIssuesCookieAndToken(t *testing.T) {
	r := csrfRouter(t)

	w := request(t, r, http.MethodGet, "/form")

	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	assert.NotEmpty(t, cookie.Value)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.NotEqual(t, cookie.Value, w.Body.String(), "o token não pode ser o próprio cookie")
}

func TestCSRF_PostWithoutTokenIsForbidden(t *testing.T) {
	r := csrfRouter(t)
	cookie, _ := csrfPair(t, r)

	w := postForm(t, r, cookie, url.Values{
		"email":    {"a@b.com"},
		"password": {"x"},
	})

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "Acesso negado")
}

func TestCSRF_PostWithoutCookieIsForbidden(t *testing.T) {
	r := csrfRouter(t)
	_, token := csrfPair(t, r)

	w := postForm(t, r, nil, url.Values{"_csrf": {token}})

	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestCSRF_ValidTokenPasses(t *testing.T) {
	r := csrfRouter(t)
	cookie, token := csrfPair(t, r)

	w := postForm(t, r, cookie, url.Values{"_csrf": {token}})

	assert.Equal(t, http.StatusOK, w.Code)
}

// O double-submit exige que cookie e token pertençam ao mesmo par.
func TestCSRF_TokenFromAnotherCookieIsForbidden(t *testing.T) {
	r := csrfRouter(t)

	_, tokenA := csrfPair(t, r)
	cookieB, _ := csrfPair(t, r)

	w := postForm(t, r, cookieB, url.Values{"_csrf": {tokenA}})

	assert.Equal(t, http.StatusForbidden, w.Code)
}

// A rotação (login/logout) limpa o cookie; o próximo GET precisa emitir um
// valor novo, diferente do anterior.
func TestCSRF_IssuesNewCookieWhenAbsent(t *testing.T) {
	r := csrfRouter(t)

	cookieA, tokenA := csrfPair(t, r)
	cookieB, tokenB := csrfPair(t, r)

	assert.NotEqual(t, cookieA.Value, cookieB.Value)
	assert.NotEqual(t, tokenA, tokenB)
}

// O header X-CSRF-Token serve os endpoints WebAuthn que enviam JSON.
func TestCSRF_AcceptsHeaderToken(t *testing.T) {
	r := csrfRouter(t)
	cookie, token := csrfPair(t, r)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/submit",
		strings.NewReader(""),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", token)
	req.AddCookie(cookie)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestCSRFJSON_ForbiddenIsJSON(t *testing.T) {
	renderer := newRenderer(t)

	r := gin.New()
	r.Use(middleware.CSRFJSON(renderer))
	r.POST("/submit", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/submit",
		strings.NewReader("{}"),
	)
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"error":"Acesso negado."}`, w.Body.String())
}

func TestCSRFJSON_HeaderPasses(t *testing.T) {
	renderer := newRenderer(t)

	r := gin.New()
	r.Use(middleware.CSRFJSON(renderer))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/submit", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/form")
	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)
	token := w.Body.String()
	require.NotEmpty(t, token)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/submit",
		strings.NewReader("{}"),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", token)
	req.AddCookie(cookie)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// Cookie com formato inválido (adulterado) é substituído, não aceito.
func TestCSRF_ReplacesMalformedCookie(t *testing.T) {
	r := csrfRouter(t)

	w := request(t, r, http.MethodGet, "/form", &http.Cookie{
		Name:  web.CSRFCookieName,
		Value: "curto",
	})

	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)
	assert.NotEqual(t, "curto", cookie.Value)
}
