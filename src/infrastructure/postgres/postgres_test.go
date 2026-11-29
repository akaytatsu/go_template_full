package postgres

import (
	"app/config"
	"testing"

	"github.com/stretchr/testify/assert"
)

func withEnvironment(t *testing.T, env config.EnvironmentVars) {
	t.Helper()

	original := config.EnvironmentVariables
	t.Cleanup(func() {
		config.EnvironmentVariables = original
	})

	config.EnvironmentVariables = env
}

func readEnvironment(t *testing.T) {
	t.Helper()

	original := config.EnvironmentVariables
	t.Cleanup(func() {
		config.EnvironmentVariables = original
	})

	config.ReadEnvironmentVars()
}

// Regressão: sslmode era fixo em "disable", então não havia como falar TLS
// com o Postgres nem configurando o ambiente.
func TestBuildDSN_UsesConfiguredSSLMode(t *testing.T) {
	withEnvironment(t, config.EnvironmentVars{
		POSTGRES_HOST:        "db",
		POSTGRES_USER:        "user",
		POSTGRES_PASSWORD:    "pass",
		POSTGRES_DB:          "database",
		POSTGRES_PORT:        5432,
		POSTGRES_SSLMODE:     "verify-full",
		POSTGRES_SSLROOTCERT: "/certs/root.crt",
	})

	dsn := buildDSN()

	assert.Contains(t, dsn, "sslmode=verify-full")
	assert.Contains(t, dsn, "sslrootcert=/certs/root.crt")
	assert.NotContains(t, dsn, "sslmode=disable")
}

func TestBuildDSN_OmitsEmptyRootCert(t *testing.T) {
	withEnvironment(t, config.EnvironmentVars{
		POSTGRES_HOST:    "db",
		POSTGRES_PORT:    5432,
		POSTGRES_SSLMODE: "require",
	})

	assert.NotContains(t, buildDSN(), "sslrootcert")
}

func TestBuildDSN_ReleaseDefaultsToRequire(t *testing.T) {
	t.Setenv("IS_RELEASE", "true")
	t.Setenv("POSTGRES_SSLMODE", "")

	readEnvironment(t)

	assert.Contains(t, buildDSN(), "sslmode=require")
}

func TestBuildDSN_DevelopmentDefaultsToDisable(t *testing.T) {
	t.Setenv("IS_RELEASE", "false")
	t.Setenv("ENV", "dev")
	t.Setenv("POSTGRES_SSLMODE", "")

	readEnvironment(t)

	assert.Contains(t, buildDSN(), "sslmode=disable")
}

// O compose de produção define ENV=prod, mas o .env de exemplo mantém
// IS_RELEASE=false.
func TestBuildDSN_EnvProdDefaultsToRequire(t *testing.T) {
	t.Setenv("IS_RELEASE", "false")
	t.Setenv("ENV", "prod")
	t.Setenv("POSTGRES_SSLMODE", "")

	readEnvironment(t)

	assert.Contains(t, buildDSN(), "sslmode=require")
}

func TestBuildDSN_ExplicitSSLModeWinsOverReleaseDefault(t *testing.T) {
	t.Setenv("IS_RELEASE", "true")
	t.Setenv("POSTGRES_SSLMODE", "verify-full")

	readEnvironment(t)

	assert.Contains(t, buildDSN(), "sslmode=verify-full")
}
