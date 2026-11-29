package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
)

// Flash é uma mensagem curta exibida uma única vez (ex.: "Sessão encerrada.").
type Flash struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// encode serializa e codifica o flash em base64 para caber no cookie.
func (f Flash) encode() (string, error) {
	raw, err := json.Marshal(f)
	if err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// decodeFlash lê e valida o valor do cookie.
func decodeFlash(value string) *Flash {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil
	}

	var flash Flash
	if err := json.Unmarshal(raw, &flash); err != nil {
		return nil
	}

	if flash.Message == "" {
		return nil
	}

	if flash.Kind == "" {
		flash.Kind = "info"
	}

	return &flash
}

// PopFlash lê o flash e expira o cookie na mesma resposta. Retorna nil quando
// não há mensagem válida.
func PopFlash(w http.ResponseWriter, r *http.Request) *Flash {
	cookie, err := r.Cookie(FlashCookieName)
	if err != nil || cookie.Value == "" {
		return nil
	}

	// Consome o cookie mesmo que o conteúdo seja inválido.
	ClearFlashCookie(w)

	return decodeFlash(cookie.Value)
}
