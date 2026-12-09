package mfa

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Config reúne o material e os identificadores das cerimônias. Os campos vazios
// caem em defaults de desenvolvimento para não quebrar testes isolados.
type Config struct {
	EncryptionKey     string
	TOTPIssuer        string
	WebAuthnRPID      string
	WebAuthnRPName    string
	WebAuthnRPOrigins []string
	WebAuthnTimeout   time.Duration
}

// UseCaseMFA implementa TOTP e WebAuthn sobre o repositório e o provedor de
// usuários.
type UseCaseMFA struct {
	repo   IRepositoryMFA
	users  UserProvider
	box    *SecretBox
	issuer string
	wa     *webauthn.WebAuthn
}

// Constantes internas do TOTP: período de 30 s, janela de ±1 período e seis
// dígitos. Não são expostas como variáveis de ambiente.
const (
	totpPeriod = 30
	totpSkew   = 1
)

// NewService cria o SecretBox e a instância WebAuthn. A biblioteca valida a
// configuração do relying party.
func NewService(repo IRepositoryMFA, users UserProvider, cfg Config) (*UseCaseMFA, error) {
	if repo == nil {
		return nil, fmt.Errorf("repositório de MFA obrigatório")
	}

	box, err := NewSecretBox(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}

	issuer := strings.TrimSpace(cfg.TOTPIssuer)
	if issuer == "" {
		issuer = "app"
	}

	rpID := strings.TrimSpace(cfg.WebAuthnRPID)
	if rpID == "" {
		rpID = "localhost"
	}

	rpName := strings.TrimSpace(cfg.WebAuthnRPName)
	if rpName == "" {
		rpName = "Go Template"
	}

	origins := cfg.WebAuthnRPOrigins
	if len(origins) == 0 {
		origins = []string{"http://localhost:8080"}
	}

	timeout := cfg.WebAuthnTimeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}

	wa, err := webauthn.New(&webauthn.Config{
		RPID:          rpID,
		RPDisplayName: rpName,
		RPOrigins:     origins,
		Timeouts: webauthn.TimeoutsConfig{
			Login: webauthn.TimeoutConfig{
				Enforce: true,
				Timeout: timeout,
			},
			Registration: webauthn.TimeoutConfig{
				Enforce: true,
				Timeout: timeout,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("configuração WebAuthn inválida: %w", err)
	}

	return &UseCaseMFA{
		repo:   repo,
		users:  users,
		box:    box,
		issuer: issuer,
		wa:     wa,
	}, nil
}
