package web_test

import (
	"app/web"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newEmailRenderer(t *testing.T) *web.EmailRenderer {
	t.Helper()

	renderer, err := web.NewEmailRenderer()
	require.NoError(t, err)

	return renderer
}

func emailView() web.EmailView {
	return web.EmailView{
		AppName:   "Cortex",
		UserName:  `Maria <script>alert(1)</script>`,
		UserEmail: "maria@example.com",
		ActionURL: "http://localhost:8080/activate?token=abc123",
		ExpiresAt: time.Now().Add(24 * time.Hour),
		ExpiresIn: "24 horas",
		Year:      2026,
		Preheader: "Defina sua senha e configure o MFA.",
	}
}

func TestEmailRendererActivationRendersLinkAndEscapesName(t *testing.T) {
	htmlBody, textBody, err := newEmailRenderer(t).RenderActivation(emailView())
	require.NoError(t, err)

	assert.Contains(t, htmlBody, "http://localhost:8080/activate?token=abc123")
	assert.Contains(t, htmlBody, "Definir senha e configurar MFA")
	assert.Contains(t, htmlBody, "24 horas")
	assert.Contains(t, htmlBody, `meta name="color-scheme" content="dark"`)
	assert.Contains(t, htmlBody, "maria@example.com")
	assert.NotContains(t, htmlBody, "<script>alert(1)</script>")
	assert.Contains(t, htmlBody, "&lt;script&gt;alert(1)&lt;/script&gt;")

	assert.Contains(t, textBody, "http://localhost:8080/activate?token=abc123")
	assert.Contains(t, textBody, "24 horas")
	assert.Contains(t, textBody, `Maria <script>alert(1)</script>`)
}

func TestEmailRendererPasswordResetRendersItsOwnCopy(t *testing.T) {
	htmlBody, textBody, err := newEmailRenderer(t).RenderPasswordReset(emailView())
	require.NoError(t, err)

	assert.Contains(t, htmlBody, "Redefina sua senha no")
	assert.Contains(t, htmlBody, `<span style="white-space:nowrap;">Cortex</span>`)
	assert.Contains(t, htmlBody, "Redefinir senha")
	assert.Contains(t, htmlBody, "Sua senha atual continua")
	assert.Contains(t, htmlBody, "http://localhost:8080/activate?token=abc123")

	assert.Contains(t, textBody, "Uma redefinição de senha foi solicitada")
	assert.Contains(t, textBody, "Sua senha atual")
	assert.Contains(t, textBody, "http://localhost:8080/activate?token=abc123")
}
