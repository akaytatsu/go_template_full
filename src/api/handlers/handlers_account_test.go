package handlers_test

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/entity"
	"app/mocks"
	"app/web"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const testActionToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func accountRouter(t *testing.T, h *handlers.AccountHandlers, register func(r *gin.Engine)) *gin.Engine {
	t.Helper()

	renderer := newRenderer(t)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})

	register(r)

	return r
}

func activeUser() *entity.EntityUser {
	return &entity.EntityUser{
		ID:        7,
		Name:      "Maria",
		Email:     "maria@example.com",
		Active:    true,
		MFAEpoch:  1,
		CreatedAt: time.Now(),
	}
}

func TestAccountActivatePageRendersValidToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ValidateToken(gomock.Any(), testActionToken, entity.ActionTokenActivation).
		Return(activeUser(), time.Now().Add(24*time.Hour), nil)

	h := handlers.NewAccountHandlers(account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := accountRouter(t, h, func(r *gin.Engine) {
		r.GET("/activate", h.ActivatePage)
	})

	w := get(t, r, "/activate?token="+testActionToken)

	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "Ativar conta")
	assert.Contains(t, body, "maria@example.com")
	assert.Contains(t, body, `name="token" value="`+testActionToken+`"`)
	assert.Contains(t, body, `name="password"`)
	assert.Contains(t, body, "Definir senha")
}

func TestAccountActivatePageInvalidTokenShowsInvalidState(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ValidateToken(gomock.Any(), testActionToken, entity.ActionTokenActivation).
		Return(nil, time.Time{}, entity.ErrInvalidActionToken)

	h := handlers.NewAccountHandlers(account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := accountRouter(t, h, func(r *gin.Engine) {
		r.GET("/activate", h.ActivatePage)
	})

	w := get(t, r, "/activate?token="+testActionToken)

	require.Equal(t, http.StatusBadRequest, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "Link inválido")
	assert.Contains(t, body, "expirou ou já foi usado")
	assert.NotContains(t, body, `name="password"`)
}

func TestAccountActivateSubmitIssuesPendingMFA(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ValidateToken(gomock.Any(), testActionToken, entity.ActionTokenActivation).
		Return(activeUser(), time.Now().Add(24*time.Hour), nil)
	account.EXPECT().Activate(gomock.Any(), testActionToken, "nova-senha-123", "nova-senha-123").
		Return(activeUser(), nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAConfirmed(7).Return(false, nil)

	h := handlers.NewAccountHandlers(account, mfaUsecase, newRenderer(t))
	r := accountRouter(t, h, func(r *gin.Engine) {
		r.POST("/activate", h.ActivateSubmit)
	})

	w := postForm(t, r, "/activate", url.Values{
		"token":            {testActionToken},
		"password":         {"nova-senha-123"},
		"confirm_password": {"nova-senha-123"},
	})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/mfa/setup", w.Header().Get("Location"))

	cookie := findCookie(t, w, web.MFAPendingCookieName)
	require.NotNil(t, cookie)

	claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(cookie.Value)
	require.NoError(t, err)
	assert.Equal(t, 7, claims.ID)
	assert.False(t, claims.PasswordChangeRequired)
}

func TestAccountActivateSubmitMismatchRerendersTokenForm(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ValidateToken(gomock.Any(), testActionToken, entity.ActionTokenActivation).
		Return(activeUser(), time.Now().Add(24*time.Hour), nil)

	h := handlers.NewAccountHandlers(account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := accountRouter(t, h, func(r *gin.Engine) {
		r.POST("/activate", h.ActivateSubmit)
	})

	w := postForm(t, r, "/activate", url.Values{
		"token":            {testActionToken},
		"password":         {"nova-senha-123"},
		"confirm_password": {"outra-senha-123"},
	})

	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "As senhas não coincidem")
	assert.Contains(t, w.Body.String(), `name="token" value="`+testActionToken+`"`)
}

func TestAccountResetSubmitRedirectsToLoginWithFlash(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ValidateToken(gomock.Any(), testActionToken, entity.ActionTokenPasswordReset).
		Return(activeUser(), time.Now().Add(time.Hour), nil)
	account.EXPECT().ResetPassword(gomock.Any(), testActionToken, "nova-senha-123", "nova-senha-123").
		Return(nil)

	h := handlers.NewAccountHandlers(account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := accountRouter(t, h, func(r *gin.Engine) {
		r.POST("/reset-password", h.ResetPasswordSubmit)
	})

	w := postForm(t, r, "/reset-password", url.Values{
		"token":            {testActionToken},
		"password":         {"nova-senha-123"},
		"confirm_password": {"nova-senha-123"},
	})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))
	assert.Contains(t, flashMessage(t, w), "Senha redefinida")
}

func TestAccountChangePasswordPageUsesThePendingFlow(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := activeUser()
	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(user, nil)

	token, _, err := user.MFAPendingTokenWithPasswordChange("/dashboard")
	require.NoError(t, err)

	h := handlers.NewAccountHandlers(
		mocks.NewMockIUsecaseAccount(ctrl),
		mocks.NewMockIUsecaseMFA(ctrl),
		newRenderer(t),
	)

	r := gin.New()
	r.Use(middleware.CSRF(newRenderer(t)))
	r.GET("/password/change", middleware.RequirePasswordChangeStage(users), h.ChangePasswordPage)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/password/change", nil)
	req.AddCookie(&http.Cookie{Name: web.MFAPendingCookieName, Value: token})
	w := perform(r, req)

	require.Equal(t, http.StatusOK, w.Code)

	body := w.Body.String()
	assert.Contains(t, body, "Troque sua senha")
	assert.Contains(t, body, "maria@example.com")
	assert.Contains(t, body, `action="/password/change"`)
}

func TestAccountChangePasswordRejectsACommonMFAToken(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := activeUser()
	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(user, nil)

	token, _, err := user.MFAPendingToken("/dashboard")
	require.NoError(t, err)

	h := handlers.NewAccountHandlers(
		mocks.NewMockIUsecaseAccount(ctrl),
		mocks.NewMockIUsecaseMFA(ctrl),
		newRenderer(t),
	)

	r := gin.New()
	r.GET("/password/change", middleware.RequirePasswordChangeStage(users), h.ChangePasswordPage)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/password/change", nil)
	req.AddCookie(&http.Cookie{Name: web.MFAPendingCookieName, Value: token})
	w := perform(r, req)

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))
}

func TestAccountChangePasswordSubmitReissuesToken(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := activeUser()
	user.MustChangePassword = true

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(user, nil)

	updated := *user
	updated.MustChangePassword = false
	updated.MFAEpoch = 2

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ChangeRequiredPassword(gomock.Any(), 7, "nova-senha-123", "nova-senha-123").
		Return(&updated, nil)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAConfirmed(7).Return(true, nil)

	token, _, err := user.MFAPendingTokenWithPasswordChange("/dashboard")
	require.NoError(t, err)

	h := handlers.NewAccountHandlers(account, mfaUsecase, newRenderer(t))

	renderer := newRenderer(t)
	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/password/change", middleware.RequirePasswordChangeStage(users), h.ChangePasswordSubmit)

	w := get(t, r, "/form")
	csrfCookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, csrfCookie)

	values := url.Values{
		"_csrf":            {w.Body.String()},
		"password":         {"nova-senha-123"},
		"confirm_password": {"nova-senha-123"},
	}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/password/change",
		strings.NewReader(values.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(csrfCookie)
	req.AddCookie(&http.Cookie{Name: web.MFAPendingCookieName, Value: token})

	w = perform(r, req)

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/mfa/verify", w.Header().Get("Location"))

	cookie := findCookie(t, w, web.MFAPendingCookieName)
	require.NotNil(t, cookie)

	claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(cookie.Value)
	require.NoError(t, err)
	assert.False(t, claims.PasswordChangeRequired)
	assert.Equal(t, 2, claims.MFAEpoch)
}

func TestAccountHandlersUnavailableTokenRenders500(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	account := mocks.NewMockIUsecaseAccount(ctrl)
	account.EXPECT().ValidateToken(gomock.Any(), testActionToken, entity.ActionTokenActivation).
		Return(nil, time.Time{}, errors.New("db fora"))

	h := handlers.NewAccountHandlers(account, mocks.NewMockIUsecaseMFA(ctrl), newRenderer(t))
	r := accountRouter(t, h, func(r *gin.Engine) {
		r.GET("/activate", h.ActivatePage)
	})

	w := get(t, r, "/activate?token="+testActionToken)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestRequireMFAStageRefusesPasswordChangeToken(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := activeUser()
	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().GetUser(7).Return(user, nil)

	token, _, err := user.MFAPendingTokenWithPasswordChange("/dashboard")
	require.NoError(t, err)

	r := gin.New()
	r.GET("/mfa/setup",
		middleware.RequireMFAStage(users, mocks.NewMockIUsecaseMFA(ctrl)),
		func(c *gin.Context) { c.String(http.StatusOK, "ok") },
	)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/mfa/setup", nil)
	req.AddCookie(&http.Cookie{Name: web.MFAPendingCookieName, Value: token})
	w := perform(r, req)

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/password/change", w.Header().Get("Location"))
}
