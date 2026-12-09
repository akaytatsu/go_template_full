package entity_test

import (
	"app/config"
	"app/entity"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMFAPendingToken_RoundTrip(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	user := entity.EntityUser{ID: 9, MFAEpoch: 4}

	token, jti, err := user.MFAPendingToken("/dashboard?tab=seguranca")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.NotEmpty(t, jti)

	claims, err := user.ValidateMFAPendingToken(token)
	require.NoError(t, err)
	require.NotNil(t, claims)

	assert.Equal(t, "mfa", claims.TokenType)
	assert.Equal(t, 9, claims.ID)
	assert.Equal(t, 4, claims.MFAEpoch)
	assert.False(t, claims.MFAVerified)
	assert.Equal(t, "/dashboard?tab=seguranca", claims.Next)
	assert.Equal(t, jti, claims.RegisteredClaims.ID)
	assert.Equal(t, "app", claims.Issuer)
	require.NotNil(t, claims.ExpiresAt)
	assert.WithinDuration(t, time.Now().Add(5*time.Minute), claims.ExpiresAt.Time, time.Minute)
}

// O token pendente não pode valer como sessão e vice-versa.
func TestMFAPendingToken_IsNotASessionToken(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	user := entity.EntityUser{ID: 3}

	pending, _, err := user.MFAPendingToken("/dashboard")
	require.NoError(t, err)

	_, err = user.ValidateToken(pending)
	require.Error(t, err)

	session, err := user.JWTTokenGenerator()
	require.NoError(t, err)

	_, err = user.ValidateMFAPendingToken(session)
	require.Error(t, err)
}

func TestMFAPendingToken_RejectsExpiredAndWrongIssuer(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	user := entity.EntityUser{ID: 1}

	expired := entity.SignedDetails{
		ID:        1,
		TokenType: "mfa",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "app",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}

	_, err := user.ValidateMFAPendingToken(signClaims(t, expired, testJWTSecret))
	require.Error(t, err)

	wrongIssuer := entity.SignedDetails{
		ID:        1,
		TokenType: "mfa",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "outro",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}

	_, err = user.ValidateMFAPendingToken(signClaims(t, wrongIssuer, testJWTSecret))
	require.Error(t, err)
}

func TestJWTTokenGenerator_IncludesMFAFields(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	user := entity.EntityUser{ID: 11, MFAVerified: true, MFAEpoch: 7}

	token, err := user.JWTTokenGenerator()
	require.NoError(t, err)

	claims, err := user.ValidateToken(token)
	require.NoError(t, err)

	assert.True(t, claims.MFAVerified)
	assert.Equal(t, 7, claims.MFAEpoch)
	assert.Equal(t, "access", claims.TokenType)
}
