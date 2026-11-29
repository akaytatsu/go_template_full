package middleware

import (
	"app/config"
	"app/web"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ContextCSRFTokenKey é a chave sob a qual o token CSRF da requisição fica
// disponível para os handlers.
const ContextCSRFTokenKey = "csrf_token"

// csrfCookieBytes é o tamanho do valor aleatório do cookie.
const csrfCookieBytes = 32

// csrfKey deriva uma chave exclusiva para o CSRF a partir do segredo JWT. Assim
// o HMAC do token não reutiliza diretamente o material de assinatura da sessão.
func csrfKey() []byte {
	mac := hmac.New(sha256.New, []byte(config.EnvironmentVariables.JWT_SECRET_KEY))
	mac.Write([]byte("csrf-key"))

	return mac.Sum(nil)
}

// csrfTokenFor calcula o token enviado no campo oculto a partir do valor do
// cookie. Como só o servidor tem a chave, um atacante cross-site não consegue
// forjar um par cookie/token válido sem ler o cookie (HttpOnly).
func csrfTokenFor(cookieValue string) string {
	mac := hmac.New(sha256.New, csrfKey())
	mac.Write([]byte(cookieValue))

	return hex.EncodeToString(mac.Sum(nil))
}

// CSRFToken devolve o token da requisição atual, para os handlers colocarem no
// campo oculto dos formulários.
func CSRFToken(c *gin.Context) string {
	value, exists := c.Get(ContextCSRFTokenKey)
	if !exists {
		return ""
	}

	token, _ := value.(string)

	return token
}

// validCSRFCookieValue garante que o cookie tem o formato esperado (32 bytes em
// base64url). Valores adulterados são substituídos por um novo.
func validCSRFCookieValue(value string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(value)

	return err == nil && len(raw) == csrfCookieBytes
}

// CSRF aplica o padrão double-submit com HMAC: em métodos seguros garante o
// cookie e expõe o token no contexto; em métodos inseguros compara o campo
// `_csrf` com o HMAC do cookie em tempo constante.
func CSRF(renderer *web.Renderer) gin.HandlerFunc {
	return func(c *gin.Context) {
		if isSafeMethod(c.Request.Method) {
			handleSafeRequest(c)

			return
		}

		cookieValue, err := c.Cookie(web.CSRFCookieName)
		submitted := c.PostForm("_csrf")

		if err != nil || cookieValue == "" || submitted == "" ||
			!hmac.Equal([]byte(submitted), []byte(csrfTokenFor(cookieValue))) {
			renderer.RenderError(c.Writer, http.StatusForbidden)
			c.Abort()

			return
		}

		c.Set(ContextCSRFTokenKey, submitted)
		c.Next()
	}
}

// handleSafeRequest emite o cookie (se necessário) e disponibiliza o token.
func handleSafeRequest(c *gin.Context) {
	cookieValue, err := c.Cookie(web.CSRFCookieName)
	if err != nil || !validCSRFCookieValue(cookieValue) {
		cookieValue = web.NewCSRFCookieValue()
		web.SetCSRFCookie(c.Writer, cookieValue)
	}

	c.Set(ContextCSRFTokenKey, csrfTokenFor(cookieValue))
	c.Next()
}

// isSafeMethod lista os métodos que não alteram estado e, portanto, não exigem
// token CSRF.
func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
