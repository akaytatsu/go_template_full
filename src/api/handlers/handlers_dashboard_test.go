package handlers_test

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/entity"
	"app/mocks"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestDashboard_RequiresAuthentication(t *testing.T) {
	renderer := newRenderer(t)
	h := handlers.NewDashboardHandlers(nil, renderer)

	r := gin.New()
	r.GET("/dashboard", middleware.RequireAuth(), h.Dashboard)

	w := get(t, r, "/dashboard")

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login?next=%2Fdashboard", w.Header().Get("Location"))
}

func TestDashboard_RendersUserProfile(t *testing.T) {
	renderer := newRenderer(t)

	user := entity.EntityUser{
		ID:       7,
		Name:     "Ana Freitas",
		Email:    "ana@example.com",
		IsAdmin:  true,
		Active:   true,
		Password: "$2a$12$hash-que-nao-pode-vazar",
	}

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(7).
		Return(entity.MFAStatus{TOTPConfirmed: true}, nil)

	h := handlers.NewDashboardHandlers(mfaUsecase, renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, user)
	})
	r.GET("/dashboard", middleware.RequireAuth(), h.Dashboard)

	w := get(t, r, "/dashboard")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))

	body := w.Body.String()
	assert.Contains(t, body, "Ana Freitas")
	assert.Contains(t, body, "ana@example.com")
	assert.Contains(t, body, "Administrador")
	assert.Contains(t, body, "Ativo")

	// O formulário de logout precisa de CSRF.
	assert.Contains(t, body, `action="/logout"`)
	assert.Contains(t, body, `name="_csrf"`)

	// O hash bcrypt nunca pode aparecer no HTML.
	assert.NotContains(t, body, "hash-que-nao-pode-vazar")
}

// html/template escapa os dados do usuário; um nome com <script> não executa.
func TestDashboard_EscapesUserData(t *testing.T) {
	renderer := newRenderer(t)

	user := entity.EntityUser{
		ID:     8,
		Name:   `Ana <script>alert("xss")</script>`,
		Email:  `ana"><img src=x onerror=alert(1)>@example.com`,
		Active: true,
	}

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(8).
		Return(entity.MFAStatus{WebAuthnCount: 1}, nil)

	h := handlers.NewDashboardHandlers(mfaUsecase, renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, user)
	})
	r.GET("/dashboard", middleware.RequireAuth(), h.Dashboard)

	w := get(t, r, "/dashboard")

	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.NotContains(t, body, "<script>alert")
	assert.NotContains(t, body, "<img src=x")
	assert.Contains(t, body, "&lt;script&gt;")
}
