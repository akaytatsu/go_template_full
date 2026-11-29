package config

import (
	"errors"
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
)

func ReadEnvironmentVars() {
	EnvironmentVariables.ISRELEASE = os.Getenv("IS_RELEASE") == "true"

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
	EnvironmentVariables.POSTGRES_PORT, _ = strconv.Atoi(os.Getenv("POSTGRES_PORT"))
	EnvironmentVariables.POSTGRES_SSLMODE = getEnvOrDefault("POSTGRES_SSLMODE", defaultPostgresSSLMode())
	EnvironmentVariables.POSTGRES_SSLROOTCERT = os.Getenv("POSTGRES_SSLROOTCERT")

	EnvironmentVariables.KAFKA_BOOTSTRAP_SERVER = os.Getenv("KAFKA_BOOTSTRAP_SERVER")
	EnvironmentVariables.KAFKA_CLIENT_ID = os.Getenv("KAFKA_CLIENT_ID")
	EnvironmentVariables.KAFKA_GROUP_ID = os.Getenv("KAFKA_GROUP_ID")

	EnvironmentVariables.EMAIL_HOST = os.Getenv("EMAIL_HOST")
	EnvironmentVariables.EMAIL_HOST_USER = os.Getenv("EMAIL_HOST_USER")
	EnvironmentVariables.EMAIL_HOST_PASSWORD = os.Getenv("EMAIL_HOST_PASSWORD")
	EnvironmentVariables.EMAIL_PORT, _ = strconv.Atoi(os.Getenv("EMAIL_PORT"))

	EnvironmentVariables.EMAIL_FROM = os.Getenv("EMAIL_FROM")

	EnvironmentVariables.DEFAULT_ADMIN_MAIL = os.Getenv("DEFAULT_ADMIN_MAIL")
	EnvironmentVariables.DEFAULT_ADMIN_PASSWORD = os.Getenv("DEFAULT_ADMIN_PASSWORD")

	// Sem valor padrão: um segredo embutido no código permitiria forjar tokens
	// contra qualquer deployment que esquecesse a variável.
	EnvironmentVariables.JWT_SECRET_KEY = os.Getenv("JWT_SECRET_KEY")
}

// defaultPostgresSSLMode exige TLS em produção. O compose de desenvolvimento
// sobe um Postgres sem TLS, então fora de produção o padrão continua disable.
// POSTGRES_SSLMODE, quando definido, sempre vence.
func defaultPostgresSSLMode() string {
	if isProduction() {
		return "require"
	}

	return "disable"
}

// isProduction aceita o release explícito ou o ENV=prod que o compose de
// produção define. O sample traz IS_RELEASE=false, então sem esta segunda
// checagem o compose de produção cairia no padrão sem TLS.
func isProduction() bool {
	return EnvironmentVariables.ISRELEASE || strings.EqualFold(os.Getenv("ENV"), "prod")
}

// Validate rejeita configurações que não podem subir com segurança. Chamado
// pelo main depois de ReadEnvironmentVars.
func (e EnvironmentVars) Validate() error {
	if strings.TrimSpace(e.JWT_SECRET_KEY) == "" {
		return ErrMissingJWTSecretKey
	}

	return nil
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return defaultValue
}
