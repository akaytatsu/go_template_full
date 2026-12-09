package handlers_test

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/entity"
	"app/mocks"
	"app/web"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"
)

func TestAdminReset_ResetsMFAAndRedirects(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	admin := entity.EntityUser{ID: 1, IsAdmin: true, MFAVerified: true}
	target := &entity.EntityUser{ID: 7, Email: "alvo@example.com"}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().ResetUserMFA(7).Return(nil)

	renderer := newRenderer(t)
	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, admin)
	})
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/admin/users/:id/mfa/reset", h.Reset)

	w := get(t, r, "/form")
	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/admin/users/7/mfa/reset",
		strings.NewReader(url.Values{"_csrf": {w.Body.String()}}.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)

	w = perform(r, req)

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/7", w.Header().Get("Location"))

	flash := findCookie(t, w, web.FlashCookieName)
	require.NotNil(t, flash)
	assert.Positive(t, flash.MaxAge)
}

func TestAdminReset_UnknownUserIsNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(99).Return(nil, gorm.ErrRecordNotFound)

	renderer := newRenderer(t)
	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 1, IsAdmin: true})
	})
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/admin/users/:id/mfa/reset", h.Reset)

	w := get(t, r, "/form")
	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/admin/users/99/mfa/reset",
		strings.NewReader(url.Values{"_csrf": {w.Body.String()}}.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)

	w = perform(r, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// adminRouter monta o handler com CSRF e um administrador fixo no contexto.
func adminRouter(t *testing.T, h *handlers.AdminHandlers, admin entity.EntityUser, register func(r *gin.Engine)) *gin.Engine {
	t.Helper()

	renderer := newRenderer(t)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, admin)
	})
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})

	register(r)

	return r
}

// postForm obtém um token CSRF válido e envia o formulário.
func postForm(t *testing.T, r *gin.Engine, path string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()

	w := get(t, r, "/form")
	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	values.Set("_csrf", w.Body.String())

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		path,
		strings.NewReader(values.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)

	return perform(r, req)
}

// flashMessage decodifica a mensagem gravada no cookie de flash.
func flashMessage(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()

	cookie := findCookie(t, w, web.FlashCookieName)
	require.NotNil(t, cookie)

	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	require.NoError(t, err)

	var flash web.Flash
	require.NoError(t, json.Unmarshal(raw, &flash))

	return flash.Message
}

func TestAdminCreateUser_CreatesPendingAndSendsInvite(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().Create(gomock.Any()).DoAndReturn(func(user *entity.EntityUser) error {
		assert.Equal(t, "Maria Silva", user.Name)
		assert.Equal(t, "maria@example.com", user.Email)
		assert.NotEmpty(t, user.Password)
		assert.NotEqual(t, "senha12345", user.Password)
		assert.True(t, user.IsAdmin)
		assert.True(t, user.Active)
		assert.True(t, user.ActivationPending)

		user.ID = 11

		return nil
	})

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().StartActivation(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, user *entity.EntityUser) error {
			assert.Equal(t, 11, user.ID)
			assert.Equal(t, "maria@example.com", user.Email)

			return nil
		})

	h := handlers.NewAdminHandlers(users, account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users", h.CreateUser)
	})

	w := postForm(t, r, "/admin/users", url.Values{
		"name":     {"Maria Silva"},
		"email":    {"maria@example.com"},
		"is_admin": {"true"},
	})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/11", w.Header().Get("Location"))
	assert.Contains(t, flashMessage(t, w), "Convite enviado")
}

func TestAdminCreateUser_EmailFailureKeepsAccountAndWarns(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().Create(gomock.Any()).DoAndReturn(func(user *entity.EntityUser) error {
		user.ID = 12

		return nil
	})

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().StartActivation(gomock.Any(), gomock.Any()).Return(errors.New("smtp fora"))

	h := handlers.NewAdminHandlers(users, account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users", h.CreateUser)
	})

	w := postForm(t, r, "/admin/users", url.Values{
		"name":  {"Maria Silva"},
		"email": {"maria@example.com"},
	})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/12", w.Header().Get("Location"))
	assert.Contains(t, flashMessage(t, w), "Reenviar convite")
}

func TestAdminCreateUser_DuplicateEmailRerendersForm(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().Create(gomock.Any()).
		Return(errors.New(`pq: duplicate key value violates unique constraint "idx_users_email" (SQLSTATE 23505)`))

	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users", h.CreateUser)
	})

	w := postForm(t, r, "/admin/users", url.Values{
		"name":     {"Maria Silva"},
		"email":    {"maria@example.com"},
		"password": {"senha12345"},
	})

	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "Já existe uma conta com este e-mail.")
}

func TestAdminUpdateUser_SelfCannotChangeRoleOrStatus(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	admin := entity.EntityUser{ID: 1, IsAdmin: true, Active: true}
	target := &entity.EntityUser{
		ID:       1,
		Name:     "Root",
		Email:    "root@root.com",
		IsAdmin:  true,
		Active:   true,
		Password: "hash-atual",
	}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(1).Return(target, nil)
	// O handler força o papel e o status atuais, mesmo com o formulário tentando
	// rebaixar e desativar a própria conta.
	users.EXPECT().AdminUpdate(1, "Root", "root@root.com", true, true).Return(nil)

	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, admin, func(r *gin.Engine) {
		r.POST("/admin/users/:id/edit", h.UpdateUser)
	})

	w := postForm(t, r, "/admin/users/1/edit", url.Values{
		"name":     {"Root"},
		"email":    {"root@root.com"},
		"is_admin": {"false"},
		"active":   {"false"},
	})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/1", w.Header().Get("Location"))
}

func TestAdminDeactivate_SelfIsForbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(1).Return(&entity.EntityUser{ID: 1, Active: true}, nil)

	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/deactivate", h.DeactivateUser)
	})

	w := postForm(t, r, "/admin/users/1/deactivate", url.Values{})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/1", w.Header().Get("Location"))
	assert.Contains(t, flashMessage(t, w), "própria conta")
}

func TestAdminDelete_RemovesUserAndReturnsToList(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{ID: 7, Name: "Alvo", Email: "alvo@example.com"}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)
	users.EXPECT().Delete(target).Return(nil)

	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/delete", h.DeleteUser)
	})

	w := postForm(t, r, "/admin/users/7/delete", url.Values{})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users", w.Header().Get("Location"))
}

func TestAdminGeneratePassword_ShowsPlaintextOnlyOnce(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{ID: 7, Name: "Alvo", Email: "alvo@example.com"}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)
	users.EXPECT().GenerateTemporaryPassword(7).Return("AbC123xyz789QwEr", nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(7).Return(entity.MFAStatus{}, nil)

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().InvalidatePasswordResetTokens(7).Return(nil)

	h := handlers.NewAdminHandlers(users, account, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/password", h.GeneratePassword)
	})

	w := postForm(t, r, "/admin/users/7/password", url.Values{})

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Body.String(), "AbC123xyz789QwEr")
	assert.Contains(t, w.Body.String(), "não será exibida novamente")
}

func TestAdminUserDetail_RendersAccountActions(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{
		ID:     7,
		Name:   "Alvo",
		Email:  "alvo@example.com",
		Active: true,
	}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(7).Return(entity.MFAStatus{TOTPConfirmed: true}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users/:id", h.UserDetailPage)
	})

	w := get(t, r, "/admin/users/7")

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "Redefinir MFA")
	assert.Contains(t, body, "Gerar senha")
	assert.Contains(t, body, "Enviar link")
	assert.Contains(t, body, "Desativar conta")
	assert.Contains(t, body, "Excluir usuário")
}

func TestAdminUserDetail_PendingAccountOffersResendInsteadOfReset(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{
		ID:                7,
		Name:              "Alvo",
		Email:             "alvo@example.com",
		Active:            true,
		ActivationPending: true,
	}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(7).Return(entity.MFAStatus{}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users/:id", h.UserDetailPage)
	})

	w := get(t, r, "/admin/users/7")

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "Reenviar convite")
	assert.NotContains(t, body, "Enviar link")
}

func TestAdminSendPasswordResetEmail_SendsAndRedirects(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{ID: 7, Name: "Alvo", Email: "alvo@example.com", Active: true}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().SendPasswordReset(gomock.Any(), 7).Return(nil)

	h := handlers.NewAdminHandlers(users, account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/password-email", h.SendPasswordResetEmail)
	})

	w := postForm(t, r, "/admin/users/7/password-email", url.Values{})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/7", w.Header().Get("Location"))
	assert.Contains(t, flashMessage(t, w), "Link de redefinição enviado")
}

func TestAdminSendPasswordResetEmail_EmailFailureFlashesError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{ID: 7, Name: "Alvo", Email: "alvo@example.com", Active: true}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().SendPasswordReset(gomock.Any(), 7).Return(errors.New("smtp fora"))

	h := handlers.NewAdminHandlers(users, account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/password-email", h.SendPasswordResetEmail)
	})

	w := postForm(t, r, "/admin/users/7/password-email", url.Values{})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Contains(t, flashMessage(t, w), "Não foi possível enviar o e-mail")
}

func TestAdminSendPasswordResetEmail_SelfIsRejected(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(1).Return(&entity.EntityUser{ID: 1, Active: true}, nil)

	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/password-email", h.SendPasswordResetEmail)
	})

	w := postForm(t, r, "/admin/users/1/password-email", url.Values{})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Contains(t, flashMessage(t, w), "própria conta")
}

func TestAdminResendActivation_SendsForPendingAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{
		ID:                7,
		Name:              "Alvo",
		Email:             "alvo@example.com",
		Active:            true,
		ActivationPending: true,
	}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ResendActivation(gomock.Any(), 7).Return(nil)

	h := handlers.NewAdminHandlers(users, account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/activation/resend", h.ResendActivation)
	})

	w := postForm(t, r, "/admin/users/7/activation/resend", url.Values{})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Contains(t, flashMessage(t, w), "Convite reenviado")
}

func TestAdminPasswordEmailConfirm_PendingAccountShowsInfo(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{
		ID:                7,
		Name:              "Alvo",
		Email:             "alvo@example.com",
		Active:            true,
		ActivationPending: true,
	}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(7).Return(entity.MFAStatus{}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users/:id/password-email", h.PasswordEmailConfirmPage)
	})

	w := get(t, r, "/admin/users/7/password-email")

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Contains(t, flashMessage(t, w), "precisa estar ativa")
}

func TestAdminDeleteConfirm_SelfIsRejected(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(1).Return(&entity.EntityUser{ID: 1, Name: "Root"}, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(1).Return(entity.MFAStatus{}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users/:id/delete", h.DeleteConfirmPage)
	})

	w := get(t, r, "/admin/users/1/delete")

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users/1", w.Header().Get("Location"))
	assert.Contains(t, flashMessage(t, w), "própria conta")
}

func TestAdminUsersPage_MapsStatusFilterToBoolean(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUsers(gomock.Any()).
		DoAndReturn(func(filters entity.EntityUserFilters) ([]entity.EntityUser, int64, error) {
			require.NotNil(t, filters.Active)
			assert.True(t, *filters.Active)

			return []entity.EntityUser{}, int64(0), nil
		})
	users.EXPECT().GetUserStats().Return(entity.EntityUserStats{
		Total:      3,
		Active:     2,
		Inactive:   1,
		WithoutMFA: 1,
	}, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatuses(gomock.Any()).Return(map[int]entity.MFAStatus{}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users", h.UsersPage)
	})

	w := get(t, r, "/admin/users?status=active")

	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "Resultados para os filtros atuais.")
	assert.Contains(t, body, "Nenhuma conta corresponde aos filtros.")
	// A faixa de balanço descreve a base inteira, não o recorte filtrado.
	assert.Contains(t, body, `<span class="balance-value">3</span>`)
	assert.Contains(t, body, `<span class="balance-value balance-value-warning">1</span>`)
}

func TestAdminUsersPage_StatsFailureRenders500(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUsers(gomock.Any()).Return([]entity.EntityUser{}, int64(0), nil)
	users.EXPECT().GetUserStats().Return(entity.EntityUserStats{}, errors.New("db fora"))

	// A falha de agregação interrompe a página antes do status de MFA.
	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users", h.UsersPage)
	})

	w := get(t, r, "/admin/users")

	require.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestAdminUsersPage_EmptyBaseInvitesFirstAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUsers(gomock.Any()).Return([]entity.EntityUser{}, int64(0), nil)
	users.EXPECT().GetUserStats().Return(entity.EntityUserStats{}, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatuses(gomock.Any()).Return(map[int]entity.MFAStatus{}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users", h.UsersPage)
	})

	w := get(t, r, "/admin/users")

	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "A base ainda está vazia.")
	assert.Contains(t, body, "Criar a primeira conta")
	assert.Contains(t, body, `<span class="balance-value">0</span>`)
}

func TestAdminUsersPage_OwnAccountShowsNoDeactivateAction(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	admin := entity.EntityUser{ID: 1, Name: "Admin", Email: "admin@example.com", IsAdmin: true, Active: true}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUsers(gomock.Any()).Return([]entity.EntityUser{admin}, int64(1), nil)
	users.EXPECT().GetUserStats().Return(entity.EntityUserStats{Total: 1, Active: 1}, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatuses([]int{1}).Return(map[int]entity.MFAStatus{
		1: {TOTPConfirmed: true},
	}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users", h.UsersPage)
	})

	w := get(t, r, "/admin/users")

	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "Sua conta")
	assert.NotContains(t, body, `href="/admin/users/1/deactivate"`)
}

func TestAdminActivate_ReturnsToListWhenRequested(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	target := &entity.EntityUser{ID: 7, Name: "Alvo", Email: "alvo@example.com", Active: false}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(target, nil)
	users.EXPECT().AdminUpdate(7, target.Name, target.Email, target.IsAdmin, true).Return(nil)

	h := handlers.NewAdminHandlers(users, nil, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.POST("/admin/users/:id/activate", h.ActivateUser)
	})

	w := postForm(t, r, "/admin/users/7/activate", url.Values{"return": {"list"}})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin/users", w.Header().Get("Location"))
}

func TestAdminUsersPage_MapsPendingFilterToBoolean(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUsers(gomock.Any()).
		DoAndReturn(func(filters entity.EntityUserFilters) ([]entity.EntityUser, int64, error) {
			require.NotNil(t, filters.ActivationPending)
			assert.True(t, *filters.ActivationPending)

			return []entity.EntityUser{}, int64(0), nil
		})
	users.EXPECT().GetUserStats().Return(entity.EntityUserStats{}, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatuses(gomock.Any()).Return(map[int]entity.MFAStatus{}, nil)

	h := handlers.NewAdminHandlers(users, nil, mfaUsecase, newRenderer(t))
	r := adminRouter(t, h, entity.EntityUser{ID: 1, IsAdmin: true}, func(r *gin.Engine) {
		r.GET("/admin/users", h.UsersPage)
	})

	w := get(t, r, "/admin/users?status=pending")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "Nenhuma conta corresponde aos filtros.")
}
