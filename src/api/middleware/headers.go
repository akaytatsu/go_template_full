package middleware

import (
	"app/config"
	"net/http"

	"github.com/gin-gonic/gin"
)

// contentSecurityPolicy permite apenas recursos do próprio site. Sem `unsafe-inline`
// para estilo/script: a interface não usa CSS nem JavaScript inline.
const contentSecurityPolicy = "default-src 'self'; " +
	"style-src 'self'; " +
	"script-src 'self'; " +
	"img-src 'self' data:; " +
	"font-src 'self'; " +
	"connect-src 'self'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'; " +
	"base-uri 'none'; " +
	"object-src 'none'"

// SecurityHeaders aplica os headers de proteção do navegador. HSTS só é
// enviado quando a conexão é TLS ou quando a aplicação está em produção (atrás
// de um proxy que termina TLS).
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.Writer.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		header.Set("Content-Security-Policy", contentSecurityPolicy)

		if c.Request.TLS != nil || config.IsProduction() {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		c.Next()
	}
}

// BodyLimit limita o corpo das requisições para evitar consumo de memória e
// formulários gigantes. O erro do limite aparece como falha de leitura do form.
func BodyLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}

		c.Next()
	}
}
