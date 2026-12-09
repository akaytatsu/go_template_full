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
		"DEFAULT_ADMIN_NAME", "POSTGRES_SSLMODE", "POSTGRES_PORT",
		"EMAIL_HOST", "EMAIL_HOST_USER", "EMAIL_HOST_PASSWORD", "EMAIL_PORT",
		"EMAIL_USE_TLS", "EMAIL_FROM", "APP_BASE_URL",
		"MFA_ENCRYPTION_KEY", "MFA_TOTP_ISSUER", "WEBAUTHN_RP_ID",
		"WEBAUTHN_RP_DISPLAY_NAME", "WEBAUTHN_RP_ORIGINS",
	} {
		t.Setenv(key, "")
	}
}

// prodMFAEnv devolve as variáveis obrigatórias em produção: MFA, WebAuthn e
// um SMTP com STARTTLS válido.
func prodMFAEnv() map[string]string {
	return map[string]string{
		"MFA_ENCRYPTION_KEY":  "0123456789abcdef0123456789abcdef",
		"WEBAUTHN_RP_ID":      "example.com",
		"WEBAUTHN_RP_ORIGINS": "https://example.com",
		"EMAIL_HOST":          "smtp.example.com",
		"EMAIL_FROM":          "noreply@example.com",
		"EMAIL_USE_TLS":       "true",
	}
}

func withProdMFA(values map[string]string) map[string]string {
	for key, value := range prodMFAEnv() {
		if _, set := values[key]; !set {
			values[key] = value
		}
	}

	return values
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
	readWith(t, withProdMFA(map[string]string{
		"ENV":            "prod",
		"GIN_MODE":       "debug",
		"JWT_SECRET_KEY": testSecret,
	}))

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
			readWith(t, withProdMFA(map[string]string{
				"ENV":                    "prod",
				"JWT_SECRET_KEY":         testSecret,
				"DEFAULT_ADMIN_PASSWORD": password,
			}))

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrWeakDefaultAdminPassword)
		})
	}
}

func TestValidate_AcceptsStrongAdminPasswordInProduction(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":                    "prod",
		"JWT_SECRET_KEY":         testSecret,
		"DEFAULT_ADMIN_PASSWORD": "S3nh4-Super-Longa!",
	}))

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

func TestValidate_RequiresMFAInProduction(t *testing.T) {
	cases := map[string]struct {
		key   string
		value string
		want  error
	}{
		"chave ausente":     {"MFA_ENCRYPTION_KEY", "", config.ErrMissingMFAKey},
		"chave curta":       {"MFA_ENCRYPTION_KEY", "curta", config.ErrWeakMFAKey},
		"chave placeholder": {"MFA_ENCRYPTION_KEY", "dev-only-insecure-mfa-key-change-me-32char", config.ErrWeakMFAKey},
		"rp id ausente": {
			"WEBAUTHN_RP_ID", "",
			config.ErrMissingWebAuthnRPID,
		},
		"origens ausentes": {
			"WEBAUTHN_RP_ORIGINS", "",
			config.ErrMissingWebAuthnOrigins,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			values := map[string]string{
				"ENV":            "prod",
				"JWT_SECRET_KEY": testSecret,
			}

			// Preenche as demais variáveis e depois aplica o caso.
			for key, value := range prodMFAEnv() {
				values[key] = value
			}

			values[tc.key] = tc.value

			readWith(t, values)

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), tc.want)
		})
	}
}

func TestValidate_RejectsHTTPOriginInProduction(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":                 "prod",
		"JWT_SECRET_KEY":      testSecret,
		"WEBAUTHN_RP_ORIGINS": "http://example.com",
	}))

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidWebAuthnOrigin)
}

func TestValidate_RejectsOriginOutsideRPID(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY":      testSecret,
		"WEBAUTHN_RP_ID":      "example.com",
		"WEBAUTHN_RP_ORIGINS": "http://evil.example",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidWebAuthnOrigin)
}

func TestValidate_RejectsOriginWithPathOrTrailingSlash(t *testing.T) {
	for _, origin := range []string{
		"http://localhost:8080/",
		"http://localhost:8080/login",
		"http://localhost:8080?x=1",
	} {
		t.Run(origin, func(t *testing.T) {
			readWith(t, map[string]string{
				"JWT_SECRET_KEY":      testSecret,
				"WEBAUTHN_RP_ORIGINS": origin,
			})

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidWebAuthnOrigin)
		})
	}
}

func TestValidate_AcceptsSubdomainOrigin(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":                 "prod",
		"JWT_SECRET_KEY":      testSecret,
		"WEBAUTHN_RP_ID":      "example.com",
		"WEBAUTHN_RP_ORIGINS": "https://app.example.com",
	}))

	require.NoError(t, config.EnvironmentVariables.Validate())
}

func TestValidate_RejectsRPIDWithPortOrScheme(t *testing.T) {
	for _, rpID := range []string{"example.com:8080", "https://example.com", "127.0.0.1"} {
		t.Run(rpID, func(t *testing.T) {
			readWith(t, withProdMFA(map[string]string{
				"ENV":                 "prod",
				"JWT_SECRET_KEY":      testSecret,
				"WEBAUTHN_RP_ID":      rpID,
				"WEBAUTHN_RP_ORIGINS": "https://example.com",
			}))

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidWebAuthnRPID)
		})
	}
}

func TestWebAuthnSettings_DefaultsWithoutRead(t *testing.T) {
	// Simula api.NewRouter(nil) sem ReadEnvironmentVars.
	original := config.EnvironmentVariables
	t.Cleanup(func() { config.EnvironmentVariables = original })

	config.EnvironmentVariables = config.EnvironmentVars{}

	rpID, displayName, origins := config.WebAuthnSettings()

	assert.Equal(t, "localhost", rpID)
	assert.NotEmpty(t, displayName)
	assert.Equal(t, []string{"http://localhost:8080"}, origins)
}

func TestValidate_RejectsInvalidEmailTLS(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY": testSecret,
		"EMAIL_USE_TLS":  "talvez",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidEmailTLS)
}

func TestValidate_RequiresFromWhenHostIsSet(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY": testSecret,
		"EMAIL_HOST":     "smtp.example.com",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrMissingEmailFrom)
}

func TestValidate_RejectsInvalidEmailFrom(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY": testSecret,
		"EMAIL_HOST":     "smtp.example.com",
		"EMAIL_FROM":     "não-é-endereço",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidEmailFrom)
}

func TestValidate_RejectsIncompleteEmailAuth(t *testing.T) {
	readWith(t, map[string]string{
		"JWT_SECRET_KEY":      testSecret,
		"EMAIL_HOST":          "smtp.example.com",
		"EMAIL_FROM":          "noreply@example.com",
		"EMAIL_HOST_USER":     "usuario",
		"EMAIL_HOST_PASSWORD": "",
	})

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrIncompleteEmailAuth)
}

func TestValidate_EmailPortRange(t *testing.T) {
	for _, port := range []string{"0", "70000"} {
		t.Run(port, func(t *testing.T) {
			readWith(t, map[string]string{
				"JWT_SECRET_KEY": testSecret,
				"EMAIL_PORT":     port,
			})

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidEmailPort)
		})
	}
}

func TestValidate_RequiresEmailHostInProduction(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":            "prod",
		"JWT_SECRET_KEY": testSecret,
		"EMAIL_HOST":     "",
	}))

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrMissingEmailHost)
}

func TestValidate_RequiresEmailTLSInProduction(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":            "prod",
		"JWT_SECRET_KEY": testSecret,
		"EMAIL_USE_TLS":  "false",
	}))

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInsecureEmailTLS)
}

func TestValidate_RejectsInvalidAppBaseURL(t *testing.T) {
	cases := []string{
		"sem-esquema",
		"http://localhost:8080/app",
		"http://localhost:8080?x=1",
		"http://user@localhost:8080",
		"ftp://localhost",
	}

	for _, base := range cases {
		t.Run(base, func(t *testing.T) {
			readWith(t, map[string]string{
				"JWT_SECRET_KEY": testSecret,
				"APP_BASE_URL":   base,
			})

			assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidBaseURL)
		})
	}
}

func TestValidate_RequiresHTTPSBaseURLInProduction(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":            "prod",
		"JWT_SECRET_KEY": testSecret,
		"APP_BASE_URL":   "http://app.example.com",
	}))

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrInvalidBaseURL)
}

func TestValidate_AcceptsHTTPSBaseURLInProduction(t *testing.T) {
	readWith(t, withProdMFA(map[string]string{
		"ENV":            "prod",
		"JWT_SECRET_KEY": testSecret,
		"APP_BASE_URL":   "https://app.example.com",
	}))

	assert.NoError(t, config.EnvironmentVariables.Validate())
}

func TestEmailBaseURL_PrefersAppBaseURL(t *testing.T) {
	original := config.EnvironmentVariables
	t.Cleanup(func() { config.EnvironmentVariables = original })

	config.EnvironmentVariables = config.EnvironmentVars{
		AppBaseURL:          "https://links.example.com/",
		WEBAUTHN_RP_ORIGINS: []string{"https://app.example.com"},
	}

	assert.Equal(t, "https://links.example.com", config.EmailBaseURL())
}

func TestEmailBaseURL_FallsBackToFirstWebAuthnOrigin(t *testing.T) {
	original := config.EnvironmentVariables
	t.Cleanup(func() { config.EnvironmentVariables = original })

	config.EnvironmentVariables = config.EnvironmentVars{
		WEBAUTHN_RP_ORIGINS: []string{"https://app.example.com", "https://outra.example.com"},
	}

	assert.Equal(t, "https://app.example.com", config.EmailBaseURL())
}

func TestReadEnvironmentVars_EmailPortDefaults(t *testing.T) {
	readWith(t, map[string]string{"EMAIL_USE_TLS": "true"})
	assert.Equal(t, 587, config.EnvironmentVariables.EMAIL_PORT)

	readWith(t, map[string]string{"EMAIL_USE_TLS": "false"})
	assert.Equal(t, 25, config.EnvironmentVariables.EMAIL_PORT)
}
