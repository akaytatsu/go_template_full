package middleware_test

import (
	"app/api/middleware"
	"app/config"
	"app/entity"
	"app/mocks"
	"app/web"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const mfaTestSecret = "0123456789abcdef0123456789abcdef"

func TestRequireMFAStage_NoCredentialsRedirects(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	r := gin.New()
	r.GET("/mfa/setup", middleware.RequireMFAStage(
		mocks.NewMockIUsecaseUser(ctrl),
		mocks.NewMockIUsecaseMFA(ctrl),
	), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/mfa/setup")

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))
}

func TestRequireMFAStage_PendingTokenResolvesFlow(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = mfaTestSecret

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := entity.EntityUser{ID: 5, Email: "user@example.com", Active: true, MFAEpoch: 2}
	token, _, err := user.MFAPendingToken("/dashboard")
	require.NoError(t, err)

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().GetUser(5).Return(&user, nil)

	var (
		flow middleware.MFAFlow
		ok   bool
	)

	r := gin.New()
	r.GET("/mfa/setup", middleware.RequireMFAStage(usecase, mocks.NewMockIUsecaseMFA(ctrl)), func(c *gin.Context) {
		flow, ok = middleware.CurrentMFAFlow(c)
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/mfa/setup", &http.Cookie{
		Name:  web.MFAPendingCookieName,
		Value: token,
	})

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, ok)
	assert.False(t, flow.FromSession)
	assert.Equal(t, 5, flow.User.ID)
	assert.Equal(t, "/dashboard", flow.Next)
}

func TestRequireMFAStage_PrefersSession(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	var flow middleware.MFAFlow

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserKey, entity.EntityUser{ID: 9, MFAVerified: true, MFAEpoch: 1})
	})
	r.GET("/mfa/setup", middleware.RequireMFAStage(
		mocks.NewMockIUsecaseUser(ctrl),
		mocks.NewMockIUsecaseMFA(ctrl),
	), func(c *gin.Context) {
		flow, _ = middleware.CurrentMFAFlow(c)
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/mfa/setup")

	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, flow.FromSession)
	assert.Equal(t, 9, flow.User.ID)
}

func TestRequireMFAStage_StaleEpochIsRejected(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = mfaTestSecret

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	stale := entity.EntityUser{ID: 5, Active: true, MFAEpoch: 2}
	token, _, err := stale.MFAPendingToken("/dashboard")
	require.NoError(t, err)

	usecase := mocks.NewMockIUsecaseUser(ctrl)
	usecase.EXPECT().GetUser(5).Return(&entity.EntityUser{ID: 5, Active: true, MFAEpoch: 3}, nil)

	r := gin.New()
	r.GET("/mfa/setup", middleware.RequireMFAStage(usecase, mocks.NewMockIUsecaseMFA(ctrl)), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	w := request(t, r, http.MethodGet, "/mfa/setup", &http.Cookie{
		Name:  web.MFAPendingCookieName,
		Value: token,
	})

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/login", w.Header().Get("Location"))
}

func TestRequireMFAVerified(t *testing.T) {
	cases := map[string]struct {
		user       entity.EntityUser
		confirmed  bool
		wantStatus int
		wantTarget string
		expectCall bool
	}{
		"verificada": {
			user:       entity.EntityUser{ID: 1, MFAVerified: true},
			wantStatus: http.StatusOK,
		},
		"nao verificada com fator": {
			user:       entity.EntityUser{ID: 2, MFAVerified: false},
			confirmed:  true,
			wantStatus: http.StatusSeeOther,
			wantTarget: "/mfa/verify",
			expectCall: true,
		},
		"nao verificada sem fator": {
			user:       entity.EntityUser{ID: 3, MFAVerified: false},
			confirmed:  false,
			wantStatus: http.StatusSeeOther,
			wantTarget: "/mfa/setup",
			expectCall: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mfaUsecase := mocks.NewMockIUsecaseMFA(ctrl)
			if tc.expectCall {
				mfaUsecase.EXPECT().MFAConfirmed(tc.user.ID).Return(tc.confirmed, nil)
			}

			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set(middleware.ContextUserKey, tc.user)
			})
			r.GET("/dashboard", middleware.RequireMFAVerified(mfaUsecase), func(c *gin.Context) {
				c.Status(http.StatusOK)
			})

			w := request(t, r, http.MethodGet, "/dashboard")

			assert.Equal(t, tc.wantStatus, w.Code)
			if tc.wantTarget != "" {
				assert.Equal(t, tc.wantTarget, w.Header().Get("Location"))
			}
		})
	}
}
