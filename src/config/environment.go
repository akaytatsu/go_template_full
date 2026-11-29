package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

var (
	EnvironmentVariables EnvironmentVars

	// ErrMissingJWTSecretKey indica que a aplicação subiu sem material de
	// assinatura JWT. Sem esse erro, qualquer token forjado com um segredo
	// conhecido seria aceito.
	ErrMissingJWTSecretKey = errors.New("JWT_SECRET_KEY must be set")

	// ErrWeakJWTSecretKey indica um segredo curto ou um placeholder conhecido.
	ErrWeakJWTSecretKey = errors.New("JWT_SECRET_KEY is too weak: use at least 32 random characters")

	// ErrDebugModeInProduction impede subir o Gin em debug num ambiente de
	// produção, onde o modo expõe rotas e detalhes internos.
	ErrDebugModeInProduction = errors.New("GIN_MODE=debug is not allowed in production")

	// ErrWeakDefaultAdminPassword rejeita senhas de exemplo em produção.
	ErrWeakDefaultAdminPassword = errors.New("DEFAULT_ADMIN_PASSWORD is too weak for production")

	// ErrInvalidTrustedProxies indica uma entrada que não é IP nem CIDR.
	ErrInvalidTrustedProxies = errors.New("TRUSTED_PROXIES contains an invalid IP or CIDR")

	// ErrInvalidCookieSecure indica um COOKIE_SECURE que não é booleano.
	ErrInvalidCookieSecure = errors.New("COOKIE_SECURE must be a boolean")

	// ErrInvalidPort indica uma porta que não é numérica.
	ErrInvalidPort = errors.New("port must be a number")
)

// jwtSecretMinLength é o tamanho mínimo aceito para o segredo HS256. Abaixo
// disso a chave tem entropia insuficiente para resistir a força bruta offline.
const jwtSecretMinLength = 32

// weakJWTSecrets são placeholders conhecidos que nunca podem assinar tokens.
var weakJWTSecrets = map[string]struct{}{
	"your-jwt-secret-key-here": {},
	"change-me":                {},
	"changeme":                 {},
	"dev-only-insecure-secret-change-me-32chars": {},
	"secret": {},
}

// weakAdminPasswords são senhas de exemplo que não podem ir para produção.
var weakAdminPasswords = map[string]struct{}{
	"admin123":     {},
	"changeme":     {},
	"password":     {},
	"changeme123!": {},
}

func ReadEnvironmentVars() {
	EnvironmentVariables = EnvironmentVars{}

	EnvironmentVariables.Env = strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	EnvironmentVariables.IsRelease = readBool("IS_RELEASE", false)
	EnvironmentVariables.AppName = getEnvOrDefault("APP_NAME", "Go Template")

	// Logging configuration
	LogLevel := getEnvOrDefault("LOG_LEVEL", "INFO")
	GinMode := getEnvOrDefault("GIN_MODE", "release")
	GormLogLevel := getEnvOrDefault("GORM_LOG_LEVEL", "WARN")

	EnvironmentVariables.LogLevel = strings.ToUpper(LogLevel)
	EnvironmentVariables.GinMode = strings.ToLower(GinMode)
	EnvironmentVariables.GormLogLevel = strings.ToUpper(GormLogLevel)

	// Read environment variables
	EnvironmentVariables.POSTGRES_DB = os.Getenv("POSTGRES_DB")
	EnvironmentVariables.POSTGRES_USER = os.Getenv("POSTGRES_USER")
	EnvironmentVariables.POSTGRES_PASSWORD = os.Getenv("POSTGRES_PASSWORD")
	EnvironmentVariables.POSTGRES_HOST = os.Getenv("POSTGRES_HOST")
	EnvironmentVariables.postgresPortRaw = os.Getenv("POSTGRES_PORT")
	EnvironmentVariables.POSTGRES_PORT = parsePort(EnvironmentVariables.postgresPortRaw)
	EnvironmentVariables.POSTGRES_SSLMODE = getEnvOrDefault("POSTGRES_SSLMODE", defaultPostgresSSLMode())
	EnvironmentVariables.POSTGRES_SSLROOTCERT = os.Getenv("POSTGRES_SSLROOTCERT")

	EnvironmentVariables.EMAIL_HOST = os.Getenv("EMAIL_HOST")
	EnvironmentVariables.EMAIL_HOST_USER = os.Getenv("EMAIL_HOST_USER")
	EnvironmentVariables.EMAIL_HOST_PASSWORD = os.Getenv("EMAIL_HOST_PASSWORD")
	EnvironmentVariables.emailPortRaw = os.Getenv("EMAIL_PORT")
	EnvironmentVariables.EMAIL_PORT = parsePort(EnvironmentVariables.emailPortRaw)

	EnvironmentVariables.EMAIL_FROM = os.Getenv("EMAIL_FROM")

	EnvironmentVariables.DefaultAdminName = getEnvOrDefault("DEFAULT_ADMIN_NAME", "Administrator")
	EnvironmentVariables.DEFAULT_ADMIN_MAIL = os.Getenv("DEFAULT_ADMIN_MAIL")
	EnvironmentVariables.DEFAULT_ADMIN_PASSWORD = os.Getenv("DEFAULT_ADMIN_PASSWORD")

	// Sem valor padrão: um segredo embutido no código permitiria forjar tokens
	// contra qualquer deployment que esquecesse a variável.
	EnvironmentVariables.JWT_SECRET_KEY = os.Getenv("JWT_SECRET_KEY")

	readTrustedProxies()
	readCookieSecure()
}

// readTrustedProxies separa TRUSTED_PROXIES por vírgula, descartando espaços e
// entradas vazias.
func readTrustedProxies() {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	EnvironmentVariables.trustedProxiesRaw = raw

	if raw == "" {
		EnvironmentVariables.TrustedProxies = nil
		return
	}

	parts := strings.Split(raw, ",")
	proxies := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			proxies = append(proxies, part)
		}
	}

	EnvironmentVariables.TrustedProxies = proxies
}

// readCookieSecure aplica COOKIE_SECURE quando definido; senão usa
// IsProduction(). Valores inválidos são registrados para Validate().
func readCookieSecure() {
	raw := strings.TrimSpace(os.Getenv("COOKIE_SECURE"))
	EnvironmentVariables.cookieSecureRaw = raw

	if raw == "" {
		EnvironmentVariables.CookieSecure = IsProduction()
		return
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		EnvironmentVariables.CookieSecure = IsProduction()
		return
	}

	EnvironmentVariables.CookieSecure = value
}

// defaultPostgresSSLMode exige TLS em produção. O compose de desenvolvimento
// sobe um Postgres sem TLS, então fora de produção o padrão continua disable.
// POSTGRES_SSLMODE, quando definido, sempre vence.
func defaultPostgresSSLMode() string {
	if IsProduction() {
		return "require"
	}

	return "disable"
}

// IsProduction aceita o release explícito ou ENV=prod (case-insensitive). O
// sample traz IS_RELEASE=false, então sem esta segunda checagem o compose de
// produção cairia no padrão sem TLS.
func IsProduction() bool {
	return EnvironmentVariables.IsRelease || strings.EqualFold(EnvironmentVariables.Env, "prod")
}

// Validate rejeita configurações que não podem subir com segurança. Chamado
// pelo main depois de ReadEnvironmentVars.
func (e EnvironmentVars) Validate() error {
	secret := strings.TrimSpace(e.JWT_SECRET_KEY)
	if secret == "" {
		return ErrMissingJWTSecretKey
	}

	if len(secret) < jwtSecretMinLength {
		return ErrWeakJWTSecretKey
	}

	// Placeholders conhecidos são fatais em produção. Em desenvolvimento o
	// sample usa um valor explicitamente inseguro para não esconder o problema.
	if IsProduction() {
		if _, weak := weakJWTSecrets[strings.ToLower(secret)]; weak {
			return ErrWeakJWTSecretKey
		}
	}

	if e.cookieSecureRaw != "" {
		if _, err := strconv.ParseBool(e.cookieSecureRaw); err != nil {
			return ErrInvalidCookieSecure
		}
	}

	if err := validatePort(e.postgresPortRaw); err != nil {
		return fmt.Errorf("%w: POSTGRES_PORT", err)
	}

	if err := validatePort(e.emailPortRaw); err != nil {
		return fmt.Errorf("%w: EMAIL_PORT", err)
	}

	for _, proxy := range e.TrustedProxies {
		if net.ParseIP(proxy) == nil {
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				return fmt.Errorf("%w: %q", ErrInvalidTrustedProxies, proxy)
			}
		}
	}

	if !IsProduction() {
		return nil
	}

	if strings.EqualFold(e.GinMode, "debug") {
		return ErrDebugModeInProduction
	}

	if password := e.DEFAULT_ADMIN_PASSWORD; password != "" {
		if len(password) < 12 {
			return ErrWeakDefaultAdminPassword
		}

		if _, weak := weakAdminPasswords[strings.ToLower(password)]; weak {
			return ErrWeakDefaultAdminPassword
		}
	}

	return nil
}

// parsePort converte a porta; valor inválido vira 0 e é rejeitado por
// Validate(), que devolve ErrInvalidPort com o nome da variável.
func parsePort(raw string) int {
	port, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}

	return port
}

// validatePort rejeita um valor não vazio que não seja numérico. Vazio continua
// permitido: as portas são opcionais fora dos fluxos que as usam.
func validatePort(raw string) error {
	if raw == "" {
		return nil
	}

	if _, err := strconv.Atoi(raw); err != nil {
		return ErrInvalidPort
	}

	return nil
}

// readBool aceita true/1/yes/on e false/0/no/off (case-insensitive). Valores
// desconhecidos caem no default, evitando que "TRUE" ou "1" fossem lidos como
// false.
func readBool(key string, defaultValue bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if raw == "" {
		return defaultValue
	}

	switch raw {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return defaultValue
	}
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return defaultValue
}
