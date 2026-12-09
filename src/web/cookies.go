package web

import (
	"app/config"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"time"
)

const (
	// SessionCookieName é o cookie HttpOnly com o JWT de sessão.
	SessionCookieName = "session"
	// CSRFCookieName é o cookie HttpOnly lido pelo double-submit do CSRF.
	CSRFCookieName = "csrf"
	// FlashCookieName carrega uma mensagem de uso único entre redirecionamentos.
	FlashCookieName = "flash"

	// MFAPendingCookieName carrega o JWT pendente (typ=mfa) de 5 minutos.
	MFAPendingCookieName = "mfa"
	// WebAuthnSessionCookieName carrega o estado assinado da cerimônia WebAuthn.
	WebAuthnSessionCookieName = "wa_session"

	// SessionMaxAge acompanha a duração de 24 h do JWT.
	SessionMaxAge = 24 * 60 * 60

	// mfaPendingMaxAge acompanha a validated de 5 minutos do token pendente.
	mfaPendingMaxAge = 5 * 60

	// csrfMaxAge é o tempo de vida do token CSRF. A rotação no login/logout
	// renova o valor antes disso.
	csrfMaxAge = SessionMaxAge

	// flashMaxAge é curto: a mensagem só precisa sobreviver ao redirect.
	flashMaxAge = 60
)

// cookieSecure decide a flag Secure. Em produção é sempre true; COOKIE_SECURE
// permite forçar true em testes locais de produção atrás de HTTP.
func cookieSecure() bool {
	return config.EnvironmentVariables.CookieSecure
}

// newCookie base monta o cookie com os atributos comuns. Sem Domain: o cookie
// fica restrito ao host que emitiu.
func newCookie(name, value string, maxAge int, expires time.Time) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure vem de COOKIE_SECURE/IsProduction; HttpOnly e SameSite são fixos.
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   cookieSecure(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
		Expires:  expires,
	}
}

// SetSessionCookie grava o JWT de sessão.
func SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, newCookie(SessionCookieName, token, SessionMaxAge, time.Now().Add(24*time.Hour)))
}

// ClearSessionCookie invalida o cookie de sessão. Os demais atributos precisam
// bater com os do SetCookie original, senão o navegador mantém o antigo.
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, newCookie(SessionCookieName, "", -1, time.Unix(1, 0)))
}

// SetMFAPendingCookie grava o token pendente de segundo fator.
func SetMFAPendingCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, newCookie(MFAPendingCookieName, token, mfaPendingMaxAge, time.Now().Add(mfaPendingMaxAge*time.Second)))
}

// ClearMFAPendingCookie invalida o token pendente.
func ClearMFAPendingCookie(w http.ResponseWriter) {
	http.SetCookie(w, newCookie(MFAPendingCookieName, "", -1, time.Unix(1, 0)))
}

// SetWebAuthnSessionCookie grava o estado assinado da cerimônia WebAuthn.
func SetWebAuthnSessionCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, newCookie(WebAuthnSessionCookieName, value, mfaPendingMaxAge, time.Now().Add(mfaPendingMaxAge*time.Second)))
}

// ClearWebAuthnSessionCookie invalida o estado da cerimônia.
func ClearWebAuthnSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, newCookie(WebAuthnSessionCookieName, "", -1, time.Unix(1, 0)))
}

// NewCSRFCookieValue gera 32 bytes aleatórios em base64url.
func NewCSRFCookieValue() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand não deve falhar; sem ele não há como emitir tokens
		// imprevisíveis, então falhar cedo é mais seguro que seguir.
		panic(err)
	}

	return base64.RawURLEncoding.EncodeToString(buf)
}

// SetCSRFCookie grava o valor-base do token CSRF.
func SetCSRFCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, newCookie(CSRFCookieName, value, csrfMaxAge, time.Now().Add(24*time.Hour)))
}

// ClearCSRFCookie remove o cookie CSRF, forçando um novo token no próximo GET.
func ClearCSRFCookie(w http.ResponseWriter) {
	http.SetCookie(w, newCookie(CSRFCookieName, "", -1, time.Unix(1, 0)))
}

// SetFlashCookie grava uma mensagem de uso único.
func SetFlashCookie(w http.ResponseWriter, flash Flash) {
	value, err := flash.encode()
	if err != nil {
		return
	}

	http.SetCookie(w, newCookie(FlashCookieName, value, flashMaxAge, time.Now().Add(flashMaxAge*time.Second)))
}

// ClearFlashCookie remove o cookie de flash.
func ClearFlashCookie(w http.ResponseWriter) {
	http.SetCookie(w, newCookie(FlashCookieName, "", -1, time.Unix(1, 0)))
}
