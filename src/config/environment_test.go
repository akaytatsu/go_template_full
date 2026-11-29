package config_test

import (
	"app/config"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Regressão: sem JWT_SECRET_KEY a aplicação caía num segredo fixo e aceitava
// tokens forjados com ele. A variável agora é obrigatória.
func TestReadEnvironmentVars_NoJWTSecretFallback(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "")

	config.ReadEnvironmentVars()

	assert.Empty(t, config.EnvironmentVariables.JWT_SECRET_KEY,
		"não deve existir segredo JWT padrão embutido")
	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrMissingJWTSecretKey)
}

func TestValidate_AcceptsJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "chave-de-teste")

	config.ReadEnvironmentVars()

	assert.NoError(t, config.EnvironmentVariables.Validate())
}

func TestValidate_RejectsBlankJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "   ")

	config.ReadEnvironmentVars()

	assert.ErrorIs(t, config.EnvironmentVariables.Validate(), config.ErrMissingJWTSecretKey)
}
