package entity_test

import (
	"app/config"
	"app/entity"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testJWTSecret = "0123456789abcdef0123456789abcdef"

func TestEntityUser_NewUserHashesPassword(t *testing.T) {
	u := entity.EntityUser{
		Name:     "Name",
		Email:    "email@email.com",
		Password: "passwordTest",
	}

	user, err := entity.NewUser(u)
	require.NoError(t, err)

	// A senha tem de sair hasheada, não em texto puro.
	assert.NotEqual(t, u.Password, user.Password)
	assert.NoError(t, user.ValidatePassword(u.Password))
}

func TestEntityUser_NewUserRejectsEmptyPassword(t *testing.T) {
	_, err := entity.NewUser(entity.EntityUser{
		Name:  "Name",
		Email: "email@email.com",
	})

	assert.Error(t, err, "senha vazia deve ser rejeitada, não hasheada")
}

func TestEntityUser_ValidatedSuccess(t *testing.T) {
	arg := entity.EntityUser{
		Name:     "Name",
		Email:    "email@email.com",
		Password: "Password",
	}

	user, err := entity.NewUser(arg)
	require.NoError(t, err)

	assert.NoError(t, user.Validate())
}

func TestEntityUser_ValidatedFail(t *testing.T) {
	// Campos obrigatórios em branco reprovam na validação da struct.
	user := entity.EntityUser{
		Name:     "",
		Email:    "",
		Password: "senha-valida",
	}

	assert.Error(t, user.GetValidated())
}

// Regressão do bug de double-bcrypt: UpdatePassword hasheia uma única vez, e a
// senha nova precisa autenticar depois.
func TestEntityUser_UpdatePasswordHashesOnce(t *testing.T) {
	user := entity.EntityUser{
		Name:     "Name",
		Email:    "email@email.com",
		Password: "senhaAntiga",
	}

	require.NoError(t, user.UpdatePassword("senhaNova123"))

	assert.NoError(t, user.ValidatePassword("senhaNova123"))
	assert.Error(t, user.ValidatePassword("senhaAntiga"))
}

func TestEntityUser_UpdatePasswordRejectsInvalid(t *testing.T) {
	user := entity.EntityUser{Password: "senhaAntiga"}

	for name, newPassword := range map[string]string{
		"vazia":             "",
		"curta":             "abc",
		"sete caracteres":   "1234567",
		"acima de 72 bytes": strings.Repeat("a", 73),
	} {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, user.UpdatePassword(newPassword))
		})
	}
}

// Em produção o custo é 12; nos testes o custo cai para o mínimo (ver
// bcryptCost). Este teste paga um único hash de custo 12 para garantir que a
// constante de produção não regrida, e confirma que o atalho de teste vale.
func TestEntityUser_ProductionPasswordCostIs12(t *testing.T) {
	hash, err := entity.GeneratePasswordProductionCost("senha-valida")
	require.NoError(t, err)

	// O prefixo $2a$12$ (ou $2b$12$) indica custo 12.
	assert.Regexp(t, `^\$2[aby]\$12\$`, hash)

	cheap, err := entity.GeneratePassword("senha-valida")
	require.NoError(t, err)
	assert.Regexp(t, `^\$2[aby]\$04\$`, cheap, "testes usam bcrypt.MinCost")
}

func TestEntityUser_ValidateToken(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	user := entity.EntityUser{ID: 42, Name: "Name", Email: "email@email.com"}

	token, err := user.JWTTokenGenerator()
	require.NoError(t, err)
	require.NotEmpty(t, token)

	claims, err := user.ValidateToken(token)
	require.NoError(t, err)
	require.NotNil(t, claims)

	assert.Equal(t, 42, claims.ID)
	assert.Equal(t, "access", claims.TokenType)
	assert.Equal(t, "app", claims.Issuer)
	assert.NotEmpty(t, claims.RegisteredClaims.ID, "o jti precisa ser preenchido")
	require.NotNil(t, claims.ExpiresAt)
	assert.WithinDuration(t, time.Now().Add(24*time.Hour), claims.ExpiresAt.Time, time.Minute)

	// Dados pessoais não trafegam no cookie.
	assert.Empty(t, claims.Subject)
}

// Dois logins do mesmo usuário devem gerar jti distintos (rotação de sessão).
func TestEntityUser_JWTTokenGeneratorRotatesJTI(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	user := entity.EntityUser{ID: 1}

	first, err := user.JWTTokenGenerator()
	require.NoError(t, err)

	second, err := user.JWTTokenGenerator()
	require.NoError(t, err)

	assert.NotEqual(t, first, second)

	firstClaims, err := user.ValidateToken(first)
	require.NoError(t, err)

	secondClaims, err := user.ValidateToken(second)
	require.NoError(t, err)

	assert.NotEqual(t, firstClaims.RegisteredClaims.ID, secondClaims.RegisteredClaims.ID)
}

// signClaims assina claims arbitrárias para os testes de rejeição.
func signClaims(t *testing.T, claims entity.SignedDetails, key string) string {
	t.Helper()

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
	require.NoError(t, err)

	return token
}

func validClaims() entity.SignedDetails {
	return entity.SignedDetails{
		ID:        1,
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "app",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
}

// Regressão: antes estes caminhos devolviam (nil, nil) e o chamador tratava
// como sucesso, com claims nil.
func TestEntityUser_ValidateTokenNeverReturnsNilNil(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	var user entity.EntityUser

	expired := validClaims()
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))

	for name, token := range map[string]string{
		"vazio":        "",
		"malformado":   "not-a-jwt",
		"com o header": "Bearer abc.def.ghi",
		"expirado":     signClaims(t, expired, testJWTSecret),
		"chave errada": signClaims(t, validClaims(), "outra-chave-com-32-caracteres-ok"),
	} {
		t.Run(name, func(t *testing.T) {
			claims, err := user.ValidateToken(token)

			require.Error(t, err)
			assert.Nil(t, claims)
		})
	}
}

func TestEntityUser_ValidateTokenRejectsUnexpectedAlg(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	// alg=none não deve ser aceito (algorithm confusion).
	token := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims())
	signed, err := token.SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	var user entity.EntityUser

	claims, err := user.ValidateToken(signed)

	require.Error(t, err)
	assert.Nil(t, claims)
}

func TestEntityUser_ValidateTokenRequiresExpiration(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	claims := validClaims()
	claims.ExpiresAt = nil

	token := signClaims(t, claims, testJWTSecret)

	var user entity.EntityUser

	parsed, err := user.ValidateToken(token)

	require.Error(t, err, "token sem exp não pode ser aceito")
	assert.Nil(t, parsed)
}

func TestEntityUser_ValidateTokenRejectsWrongIssuer(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	claims := validClaims()
	claims.Issuer = "outro-emissor"

	var user entity.EntityUser

	parsed, err := user.ValidateToken(signClaims(t, claims, testJWTSecret))

	require.Error(t, err)
	assert.Nil(t, parsed)
}

func TestEntityUser_ValidateTokenRejectsWrongType(t *testing.T) {
	config.EnvironmentVariables.JWT_SECRET_KEY = testJWTSecret

	for name, tokenType := range map[string]string{
		"refresh": "refresh",
		"ausente": "",
	} {
		t.Run(name, func(t *testing.T) {
			claims := validClaims()
			claims.TokenType = tokenType

			var user entity.EntityUser

			parsed, err := user.ValidateToken(signClaims(t, claims, testJWTSecret))

			require.Error(t, err)
			assert.Nil(t, parsed)
		})
	}
}
