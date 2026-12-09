package handlers_test

import (
	"app/entity"
	"app/mocks"
	"app/web"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestLoginWithTemporaryPasswordForcesChangeBeforeMFA(t *testing.T) {
	withJWTSecret(t)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	user := &entity.EntityUser{
		ID:                 7,
		Name:               "Maria",
		Email:              "maria@example.com",
		Active:             true,
		ActivationPending:  true,
		MustChangePassword: true,
		MFAEpoch:           1,
	}

	users := mocks.NewMockIUsecaseUser(ctrl)
	users.EXPECT().LoginUser("maria@example.com", "temp-123456").Return(user, nil)

	// Nenhuma consulta de MFA: a troca de senha acontece antes do segundo fator.
	r := authRouterWithMFA(t, users, mocks.NewMockIUsecaseMFA(ctrl))

	cookie, token := loginCSRF(t, r)

	w := postLogin(t, r, cookie, url.Values{
		"email":    {"maria@example.com"},
		"password": {"temp-123456"},
		"_csrf":    {token},
		"next":     {"/dashboard"},
	})

	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/password/change", w.Header().Get("Location"))

	pending := findCookie(t, w, web.MFAPendingCookieName)
	require.NotNil(t, pending)

	claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(pending.Value)
	require.NoError(t, err)
	assert.True(t, claims.PasswordChangeRequired)
	assert.Equal(t, 1, claims.MFAEpoch)

	cleared := findCookie(t, w, web.SessionCookieName)
	require.NotNil(t, cleared)
	assert.Equal(t, -1, cleared.MaxAge)
}
