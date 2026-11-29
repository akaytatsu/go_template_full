package middleware_test

import (
	"app/api/middleware"
	"app/entity"
	"app/mocks"
	"app/web"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func newRenderer(t *testing.T) *web.Renderer {
	t.Helper()

	renderer, err := web.NewRenderer()
	require.NoError(t, err)

	return renderer
}

func request(t *testing.T, r *gin.Engine, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func TestCurrentUser_WithoutMiddleware(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, ok := middleware.CurrentUser(c)

	assert.False(t, ok)
}

func TestLoadUser_NoCookieIsAnonymous(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// Sem cookie, o usecase nem é consultado.
	usecase := mocks.NewMockIUsecaseUser(ctrl)

	var found bool

	r := gin.New()
	r.Use(middleware.LoadUser(usecase))
	r.GET("/", func(c *gin.Context) {
		_, found = middleware.CurrentUser(c)
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.False(t, found)
}

func TestLoadUser_ResolvesSessionCookie(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().GetUserByToken("token-ok").
		Return(&entity.EntityUser{ID: 7, Email: "user@example.com"}, nil)

	var (
		fromContext entity.EntityUser
		ok          bool
	)

	r := gin.New()
	r.Use(middleware.LoadUser(usecase))
	r.GET("/", func(c *gin.Context) {
		fromContext, ok = middleware.CurrentUser(c)
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/", &http.Cookie{
		Name:  web.SessionCookieName,
		Value: "token-ok",
	})

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, ok)
	assert.Equal(t, 7, fromContext.ID)
}

// Cookie inválido não pode bloquear a navegação: a requisição segue anônima e o
// cookie é limpo.
func TestLoadUser_ClearsInvalidCookie(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().GetUserByToken("token-ruim").
		Return(nil, errors.New("invalid token"))

	var found bool

	r := gin.New()
	r.Use(middleware.LoadUser(usecase))
	r.GET("/", func(c *gin.Context) {
		_, found = middleware.CurrentUser(c)
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/", &http.Cookie{
		Name:  web.SessionCookieName,
		Value: "token-ruim",
	})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.False(t, found)

	cleared := findCookie(t, w, web.SessionCookieName)
	require.NotNil(t, cleared)
	assert.Negative(t, cleared.MaxAge)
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

func TestRequireAuth_RedirectsAnonymousWithNext(t *testing.T) {
	r := gin.New()
	r.GET("/dashboard", middleware.RequireAuth(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/dashboard?tab=perfil")

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login?next=%2Fdashboard%3Ftab%3Dperfil", w.Header().Get("Location"))
}

func TestRequireAuth_AllowsAuthenticated(t *testing.T) {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 1})
	})
	r.GET("/dashboard", middleware.RequireAuth(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/dashboard")

	assert.Equal(t, http.StatusOK, w.Code)
}

// Logout anônimo não deve carregar `next`, senão o usuário volta ao POST.
func TestRequireAuth_LogoutRedirectHasNoNext(t *testing.T) {
	r := gin.New()
	r.POST("/logout", middleware.RequireAuth(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodPost, "/logout")

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))
}

func TestRequireAdmin(t *testing.T) {
	t.Run("sem usuario devolve 403", func(t *testing.T) {
		r := gin.New()
		r.GET("/admin", middleware.RequireAdmin(newRenderer(t)), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		w := request(t, r, http.MethodGet, "/admin")

		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Contains(t, w.Body.String(), "Acesso negado")
	})

	t.Run("usuario comum devolve 403", func(t *testing.T) {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 2, IsAdmin: false})
		})
		r.GET("/admin", middleware.RequireAdmin(newRenderer(t)), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		w := request(t, r, http.MethodGet, "/admin")

		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("administrador passa", func(t *testing.T) {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 1, IsAdmin: true})
		})
		r.GET("/admin", middleware.RequireAdmin(newRenderer(t)), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		w := request(t, r, http.MethodGet, "/admin")

		assert.Equal(t, http.StatusOK, w.Code)
	})
}
