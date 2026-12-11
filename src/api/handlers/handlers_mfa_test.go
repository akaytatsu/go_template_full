package handlers_test

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/entity"
	"app/mocks"
	"app/web"
	"context"
	"image"
	"image/color"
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

func mfaFlowMiddleware(user entity.EntityUser) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, user)
		c.Set(middleware.ContextMFAFlowKey, middleware.MFAFlow{User: user, FromSession: true})
	}
}

// A confirmação do TOTP emite a sessão verificada e limpa o token pendente.
func TestTOTPConfirm_IssuesVerifiedSession(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Email: "user@example.com", Active: true, MFAEpoch: 1}

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(5).Return(entity.MFAStatus{}, nil)
	mfaUsecase.EXPECT().ConfirmTOTP(5, "123456").Return(nil)

	renderer := newRenderer(t)
	h := handlers.NewMFAHandlers(mfaUsecase, renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/mfa/totp/confirm", mfaFlowMiddleware(user), h.TOTPConfirm)

	w := get(t, r, "/form")
	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)
	token := w.Body.String()
	require.NotEmpty(t, token)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/mfa/totp/confirm",
		strings.NewReader(url.Values{
			"_csrf": {token},
			"code":  {"123456"},
		}.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)

	w = perform(r, req)

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/dashboard", w.Header().Get("Location"))

	session := findCookie(t, w, web.SessionCookieName)
	require.NotNil(t, session)
	assert.NotEmpty(t, session.Value)

	claims, err := (&entity.EntityUser{}).ValidateToken(session.Value)
	require.NoError(t, err)
	assert.True(t, claims.MFAVerified)
	assert.Equal(t, 5, claims.ID)

	pending := findCookie(t, w, web.MFAPendingCookieName)
	require.NotNil(t, pending)
	assert.Negative(t, pending.MaxAge)
}

func TestTOTPConfirm_InvalidCodeRendersError(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Email: "user@example.com", Active: true}

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(5).Return(entity.MFAStatus{}, nil)
	mfaUsecase.EXPECT().ConfirmTOTP(5, "000000").Return(entity.ErrInvalidTOTP)
	mfaUsecase.EXPECT().GenerateTOTPSecret(5, "user@example.com").
		Return(nil, entity.ErrTOTPNotConfigured)

	renderer := newRenderer(t)
	h := handlers.NewMFAHandlers(mfaUsecase, renderer)

	r := gin.New()
	r.Use(middleware.CSRF(renderer))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, middleware.CSRFToken(c))
	})
	r.POST("/mfa/totp/confirm", mfaFlowMiddleware(user), h.TOTPConfirm)

	w := get(t, r, "/form")
	cookie := findCookie(t, w, web.CSRFCookieName)
	require.NotNil(t, cookie)

	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/mfa/totp/confirm",
		strings.NewReader(url.Values{
			"_csrf": {w.Body.String()},
			"code":  {"000000"},
		}.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(cookie)

	w = perform(r, req)

	// O erro de regeneração vira página 500; o essential é não emitir sessão.
	assert.NotEqual(t, http.StatusSeeOther, w.Code)
	assert.Nil(t, findCookie(t, w, web.SessionCookieName))
}

func TestTOTPQR_ReturnsPNGWithoutCache(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Active: true}

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.Black)

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(5).Return(entity.MFAStatus{}, nil)
	mfaUsecase.EXPECT().GetTOTPQR(5).Return(img, nil)

	h := handlers.NewMFAHandlers(mfaUsecase, newRenderer(t))

	r := gin.New()
	r.GET("/mfa/totp/qr", mfaFlowMiddleware(user), h.TOTPQR)

	w := get(t, r, "/mfa/totp/qr")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "image/png", w.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.NotEmpty(t, w.Body.Bytes())
}

func TestSetupPage_ListsCredentialsForVerifiedSession(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Name: "Ana", Email: "user@example.com", Active: true, MFAVerified: true}

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(5).Return(entity.MFAStatus{WebAuthnCount: 1}, nil)
	mfaUsecase.EXPECT().ListWebAuthnCredentials(5).Return([]entity.WebAuthnCredentialInfo{
		{ID: 1, Provider: "Chrome no Mac", CreatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)},
	}, nil)

	h := handlers.NewMFAHandlers(mfaUsecase, newRenderer(t))

	r := gin.New()
	r.Use(middleware.CSRF(newRenderer(t)))
	r.GET("/mfa/setup", mfaFlowMiddleware(user), h.SetupPage)

	w := get(t, r, "/mfa/setup")

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "Chrome no Mac")
	assert.Contains(t, w.Body.String(), "Somente neste dispositivo")
}

// Falha ao listar não derruba a página: a lista apenas some.
func TestSetupPage_CredentialListErrorStillRenders(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Name: "Ana", Email: "user@example.com", Active: true, MFAVerified: true}

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(5).Return(entity.MFAStatus{WebAuthnCount: 1}, nil)
	mfaUsecase.EXPECT().ListWebAuthnCredentials(5).Return(nil, entity.ErrInvalidCredential)

	h := handlers.NewMFAHandlers(mfaUsecase, newRenderer(t))

	r := gin.New()
	r.Use(middleware.CSRF(newRenderer(t)))
	r.GET("/mfa/setup", mfaFlowMiddleware(user), h.SetupPage)

	w := get(t, r, "/mfa/setup")

	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "credential-list")
}

// No fluxo pendente (senha sem segundo fator) a lista não é consultada; o
// mock estrito falha se ListWebAuthnCredentials for chamado.
func TestSetupPage_PendingFlowSkipsCredentialList(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Email: "user@example.com", Active: true}

	mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
	mfaUsecase.EXPECT().MFAStatus(5).Return(entity.MFAStatus{}, nil)

	h := handlers.NewMFAHandlers(mfaUsecase, newRenderer(t))

	r := gin.New()
	r.Use(middleware.CSRF(newRenderer(t)))
	r.GET("/mfa/setup", func(c *gin.Context) {
		c.Set(middleware.ContextMFAFlowKey, middleware.MFAFlow{User: user, FromSession: false})
	}, h.SetupPage)

	w := get(t, r, "/mfa/setup")

	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "credential-list")
}
