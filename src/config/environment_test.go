package config_test

import (
	"app/config"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSecret é longo o suficiente (>= 32 caracteres) para a validação.
const testSecret = "0123456789abcdef0123456789abcdef"

// cleanEnv zera as variáveis que influenciam Validate/IsProduction, para que o
// ambiente da máquina não vaze para os testes.
func cleanEnv(t *testing.T) {
	t.Helper()

	for _, key := range []string{
		"ENV", "IS_RELEASE", "APP_NAME", "GIN_MODE", "LOG_LEVEL",
		"GORM_LOG_LEVEL", "JWT_SECRET_KEY", "COOKIE_SECURE",
		"TRUSTED_PROXIES", "DEFAULT_ADMIN_MAIL", "DEFAULT_ADMIN_PASSWORD",
		"DEFAULT_ADMIN_NAME", "POSTGRES_SSLMODE", "POSTGRES_PORT", "EMAIL_PORT",
	} {
		t.Setenv(key, "")
	}
}

func readWith(t *testing.T, values map[string]string) {
	t.Helper()

	cleanEnv(t)

	for key, value := range values {
		t.Setenv(key, value)
	}

	config.ReadEnvironmentVars()
}

// Regressão: sem JWT_SECRET_KEY a aplicação caía num segredo fixo e aceitava
// tokens forjados com ele.
func TestReadEnvironmentVars_NoJWTSecretFallback(t *testing.T) {
	readWith(t, nil)

	assert.Empty(t, config.EnvironmentVariables.JWT_SECRET_KEY)
	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrMissingJWTSecretKey)
}

func TestValidate_AcceptsStrongJWTSecret(t *testing.T) {
	readWith(t, map[string]string{"JWT_SECRET_KEY": testSecret})

	assert.NoError(t, config.EnvironmentVariables.Validate())
}

func TestValidate_RejectsBlankJWTSecret(t *testing.T) {
	readWith(t, map[string]string{"JWT_SECRET_KEY": "   "})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrMissingJWTSecretKey)
}

// Segredo curto tem entropia insuficiente para HS256.
func TestValidate_RejectsShortJWTSecret(t *testing.T) {
	readWith(t, map[string]string{"JWT_SECRET_KEY": "chave-de-teste"})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrWeakJWTSecretKey)
}

// Placeholders conhecidos são rejeitados em produção mesmo com 32+ caracteres.
func TestValidate_RejectsPlaceholderJWTSecretInProduction(t *testing.T) {
	readWith(t, map[string]string{
		"ENV":            "prod",
		"JWT_SECRET_KEY": "dev-only-insecure-secret-change-me-32chars",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrWeakJWTSecretKey)
}

// Fora de produção, o sample precisa subir para o desenvolvimento funcionar.
func TestValidate_AllowsDevPlaceholderSecret(t *testing.T) {
	readWith(t, map[string]string{
		"ENV":            "dev",
		"JWT_SECRET_KEY": "dev-only-insecure-secret-change-me-32chars",
	})

	assert.NoError(t, config.EnvironmentVariables.Validate())
}

// IS_RELEASE é lido de forma case-insensitive e aceita 1/true.
func TestReadEnvironmentVars_IsReleaseCaseInsensitive(t *testing.T) {
	cases := map[string]bool{
		"true":  true,
		"TRUE":  true,
		"True":  true,
		"1":     true,
		"false": false,
		"0":     false,
		"":      false,
	}

	for raw, want := range cases {
		t.Run(raw, func(t *testing.T) {
			readWith(t, map[string]string{"IS_RELEASE": raw})

			assert.Equal(t, want, config.EnvironmentVariables.IsRelease)
		})
	}
}

func TestIsProduction(t *testing.T) {
	readWith(t, map[string]string{"ENV": "PROD"})
	assert.True(t, config.IsProduction())

	readWith(t, map[string]string{"ENV": "dev", "IS_RELEASE": "true"})
	assert.True(t, config.IsProduction())

	readWith(t, map[string]string{"ENV": "dev", "IS_RELEASE": "false"})
	assert.False(t, config.IsProduction())
}

func TestValidate_RejectsDebugModeInProduction(t *testing.T) {
	readWith(t, map[string]string{
		"ENV":            "prod",
		"GIN_MODE":       "debug",
		"JWT_SECRET_KEY": testSecret,
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrDebugModeInProduction)
}

func TestValidate_AllowsDebugModeOutsideProduction(t *testing.T) {
	readWith(t, map[string]string{
		"ENV":            "dev",
		"GIN_MODE":       "debug",
		"JWT_SECRET_KEY": testSecret,
	})

	assert.NoError(t, config.EnvironmentVariables.Validate())
}

func TestValidate_RejectsWeakAdminPasswordInProduction(t *testing.T) {
	cases := map[string]string{
		"denylist":       "ChangeMe123!",
		"curta":          "curta",
		"denylist admin": "admin123",
	}

	for name, password := range cases {
		t.Run(name, func(t *testing.T) {
			readWith(t, map[string]string{
				"ENV":                    "prod",
				"JWT_SECRET_KEY":         testSecret,
				"DEFAULT_ADMIN_PASSWORD": password,
			})

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrWeakDefaultAdminPassword)
		})
	}
}

func TestValidate_AcceptsStrongAdminPasswordInProduction(t *testing.T) {
	readWith(t, map[string]string{
		"ENV":                    "prod",
		"JWT_SECRET_KEY":         testSecret,
		"DEFAULT_ADMIN_PASSWORD": "S3nh4-Super-Longa!",
	})

	assert.NoError(t, config.EnvironmentVariables.Validate())
}

func TestValidate_ParsesTrustedProxies(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY":  testSecret,
		"TRUSTED_PROXIES": "10.0.0.1, 192.168.0.0/16",
	})

	require.NoError(t, config.EnvironmentVariables.Validate())
	assert.Equal(t, []string{"10.0.0.1", "192.168.0.0/16"}, config.EnvironmentVariables.TrustedProxies)
}

func TestValidate_RejectsInvalidTrustedProxy(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY":  testSecret,
		"TRUSTED_PROXIES": "10.0.0.1, not-a-proxy",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidTrustedProxies)
}

func TestReadEnvironmentVars_CookieSecure(t *testing.T) {
	t.Run("explicito true", func(t *testing.T) {
		readWith(t, map[string]string{"COOKIE_SECURE": "true"})

		assert.True(t, config.EnvironmentVariables.CookieSecure)
	})

	t.Run("explicito false", func(t *testing.T) {
		readWith(t, map[string]string{"ENV": "prod", "COOKIE_SECURE": "false"})

		assert.False(t, config.EnvironmentVariables.CookieSecure)
	})

	t.Run("padrao segue producao", func(t *testing.T) {
		readWith(t, map[string]string{"ENV": "prod"})

		assert.True(t, config.EnvironmentVariables.CookieSecure)
	})

	t.Run("invalido", func(t *testing.T) {
		readWith(t, map[string]string{
			"JWT_SECRET_KEY": testSecret,
			"COOKIE_SECURE":  "not-a-bool",
		})

		assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidCookieSecure)
	})
}

func TestReadEnvironmentVars_Defaults(t *testing.T) {
	readWith(t, nil)

	assert.Equal(t, "Go Template", config.EnvironmentVariables.AppName)
	assert.Equal(t, "Administrator", config.EnvironmentVariables.DefaultAdminName)
}

// Regressão: a porta era convertida com o erro descartado, então um valor
// inválido virava 0 sem aviso.
func TestValidate_RejectsInvalidPort(t *testing.T) {
	cases := map[string]string{
		"postgres": "POSTGRES_PORT",
		"email":    "EMAIL_PORT",
	}

	for name, key := range cases {
		t.Run(name, func(t *testing.T) {
			readWith(t, map[string]string{
				"JWT_SECRET_KEY": testSecret,
				key:              "not-a-port",
			})

			err := config.EnvironmentVariables.Validate()
			require.ErrorIs(t, err, config.ErrInvalidPort)
			assert.Contains(t, err.Error(), key)
		})
	}
}

func TestValidate_AcceptsValidPorts(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY": testSecret,
		"POSTGRES_PORT":  "5432",
		"EMAIL_PORT":     "1025",
	})

	require.NoError(t, config.EnvironmentVariables.Validate())
	assert.Equal(t, 5432, config.EnvironmentVariables.POSTGRES_PORT)
	assert.Equal(t, 1025, config.EnvironmentVariables.EMAIL_PORT)
}
