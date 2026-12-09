package web

import (
	"app/config"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"golang.org/x/crypto/hkdf"
)

// ErrInvalidWASession indica estado WebAuthn ausente, adulterado ou expirado.
var ErrInvalidWASession = errors.New("invalid webauthn session")

const (
	// waSessionInfo separa a chave do cookie WebAuthn do segredo de sessão.
	waSessionInfo = "webauthn-session-v1"
	waSessionKey  = 32
)

// WASession é o estado de uma cerimônia WebAuthn. O desafio fica num cookie
// assinado (não num store server-side), ligado ao fluxo, ao usuário e ao epoch.
type WASession struct {
	Data    webauthn.SessionData `json:"data"`
	Flow    string               `json:"flow"`
	UserID  int                  `json:"uid,omitempty"`
	Epoch   int                  `json:"epoch,omitempty"`
	Expires time.Time            `json:"exp"`
}

// waSessionSigningKey deriva a chave HMAC do cookie a partir de JWT_SECRET_KEY.
func waSessionSigningKey() []byte {
	reader := hkdf.New(sha256.New, []byte(config.EnvironmentVariables.JWT_SECRET_KEY), nil, []byte(waSessionInfo))
	key := make([]byte, waSessionKey)
	// sha256 nunca falha na leitura.
	if _, err := io.ReadFull(reader, key); err != nil {
		panic(err)
	}

	return key
}

// EncodeWASession serializa e assina o estado.
func EncodeWASession(session WASession) (string, error) {
	payload, err := json.Marshal(session)
	if err != nil {
		return "", err
	}

	mac := hmac.New(sha256.New, waSessionSigningKey())
	mac.Write(payload)

	return base64.RawURLEncoding.EncodeToString(payload) + "." +
		base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// DecodeWASession valida a assinatura e a expiração. A comparação do MAC é em
// tempo constante.
func DecodeWASession(value string) (*WASession, error) {
	encodedPayload, encodedMAC, ok := strings.Cut(value, ".")
	if !ok || encodedPayload == "" || encodedMAC == "" {
		return nil, ErrInvalidWASession
	}

	payload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return nil, ErrInvalidWASession
	}

	providedMAC, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	if err != nil {
		return nil, ErrInvalidWASession
	}

	mac := hmac.New(sha256.New, waSessionSigningKey())
	mac.Write(payload)

	if !hmac.Equal(providedMAC, mac.Sum(nil)) {
		return nil, ErrInvalidWASession
	}

	var session WASession
	if err := json.Unmarshal(payload, &session); err != nil {
		return nil, ErrInvalidWASession
	}

	if session.Flow == "" || session.Expires.IsZero() || time.Now().After(session.Expires) {
		return nil, ErrInvalidWASession
	}

	return &session, nil
}

// SetWASessionCookie assina e grava o estado da cerimônia.
func SetWASessionCookie(w http.ResponseWriter, session WASession) error {
	value, err := EncodeWASession(session)
	if err != nil {
		return err
	}

	SetWebAuthnSessionCookie(w, value)

	return nil
}
