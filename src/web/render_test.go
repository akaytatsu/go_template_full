package web_test

import (
	"app/config"
	"app/entity"
	"app/pkg/buildinfo"
	"app/web"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRenderer(t *testing.T) *web.Renderer {
	t.Helper()

	renderer, err := web.NewRenderer()
	require.NoError(t, err)

	return renderer
}

func TestNewRenderer(t *testing.T) {
	assert.NotNil(t, newRenderer(t))
}

func TestRender_LoginPage(t *testing.T) {
	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusOK, "login", web.PageData{
		Title:   "Entrar",
		AppName: "Go Template",
		CSRF:    "token-csrf",
		Next:    "/dashboard",
	})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))

	body := w.Body.String()
	assert.Contains(t, body, "Entrar")
	assert.Contains(t, body, "Use suas credenciais")
	assert.Contains(t, body, `name="_csrf"`)
	assert.Contains(t, body, "token-csrf")
	assert.Contains(t, body, `name="next"`)
}

func TestRender_LoginPageUsesVersionedAssets(t *testing.T) {
	version, err := web.StaticVersion()
	require.NoError(t, err)

	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusOK, "login", web.PageData{
		Title:   "Entrar",
		AppName: "Go Template",
	})

	body := w.Body.String()
	assert.Contains(t, body, "/static/"+version+"/css/app.css")
	assert.Contains(t, body, "/static/"+version+"/js/webauthn.js")
	assert.Contains(t, body, "/static/"+version+"/favicon.svg")
	assert.Contains(t, body, "/static/"+version+"/fonts/inter-400.woff2")
	assert.NotContains(t, body, "?v=")
}

func TestRender_LoginPageShowsErrorAndPreservesEmail(t *testing.T) {
	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusUnauthorized, "login", web.PageData{
		Title: "Entrar",
		CSRF:  "tok",
		Next:  "/dashboard",
		Email: "user@example.com",
		Error: "E-mail ou senha inválidos.",
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), `role="alert"`)
	assert.Contains(t, w.Body.String(), "E-mail ou senha inválidos.")
	assert.Contains(t, w.Body.String(), "user@example.com")
}

func TestRender_DashboardEscapesUserData(t *testing.T) {
	w := httptest.NewRecorder()

	view := web.NewUserView(entity.EntityUser{
		ID:        1,
		Name:      `Ana <script>alert("xss")</script>`,
		Email:     `ana"><script>alert(1)</script>@example.com`,
		CreatedAt: time.Date(2024, 5, 2, 10, 30, 0, 0, time.UTC),
	})

	newRenderer(t).Render(w, http.StatusOK, "dashboard", web.PageData{
		Title: "Painel",
		User:  &view,
		CSRF:  "tok",
	})

	body := w.Body.String()

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, body, "Olá,")
	assert.Contains(t, body, "02/05/2024")
	assert.NotContains(t, body, "<script>alert")
	assert.Contains(t, body, "&lt;script&gt;")
}

// O hash bcrypt nunca pode chegar ao template, nem por engano.
func TestRender_DashboardNeverIncludesPasswordHash(t *testing.T) {
	w := httptest.NewRecorder()

	view := web.NewUserView(entity.EntityUser{
		ID:       1,
		Name:     "Ana",
		Email:    "ana@example.com",
		Password: "HASH-BCRYPT-SECRETO",
	})

	newRenderer(t).Render(w, http.StatusOK, "dashboard", web.PageData{
		Title: "Painel",
		User:  &view,
		CSRF:  "tok",
	})

	assert.NotContains(t, w.Body.String(), "HASH-BCRYPT-SECRETO")
}

func TestRenderError(t *testing.T) {
	cases := map[int]string{
		http.StatusBadRequest:          "Requisição inválida",
		http.StatusForbidden:           "Acesso negado",
		http.StatusNotFound:            "Página não encontrada",
		http.StatusMethodNotAllowed:    "Método não permitido",
		http.StatusTooManyRequests:     "Muitas tentativas",
		http.StatusInternalServerError: "Erro interno",
	}

	for status, title := range cases {
		t.Run(title, func(t *testing.T) {
			w := httptest.NewRecorder()

			newRenderer(t).RenderError(w, status)

			assert.Equal(t, status, w.Code)
			assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
			assert.Contains(t, w.Body.String(), title)
			assert.Contains(t, w.Body.String(), "/dashboard")
			assert.Contains(t, w.Body.String(), "/login")
		})
	}
}

func TestSafeNext(t *testing.T) {
	cases := map[string]string{
		"vazio":             "",
		"absoluta https":    "https://evil.example",
		"absoluta http":     "http://evil.example/x",
		"protocol relative": "//evil.example",
		"barra invertida":   `/\evil.example`,
		"javascript":        "javascript:alert(1)",
		"data":              "data:text/html,<script>alert(1)</script>",
		"sem barra inicial": "dashboard",
		"crlf":              "/x\r\nSet-Cookie: evil=1",
		"crlf percent":      "/x%0d%0aSet-Cookie:evil=1",
		"barras percent":    "/%2f%2fevil.example",
		"barra invertida %": "/%5cevil.example",
		"nul":               "/x\x00y",
	}

	fallback := "/dashboard"

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, fallback, web.SafeNext(raw, fallback))
		})
	}
}

func TestSafeNextAllowsRelativePaths(t *testing.T) {
	for _, raw := range []string{
		"/dashboard",
		"/dashboard?tab=perfil",
		"/dashboard#sessao",
		"/login?next=%2Fdashboard",
	} {
		t.Run(raw, func(t *testing.T) {
			assert.Equal(t, raw, web.SafeNext(raw, "/dashboard"))
		})
	}
}

func TestSafeNextUsesDefaultFallback(t *testing.T) {
	assert.Equal(t, "/dashboard", web.SafeNext("https://evil", ""))
}

func TestInitials(t *testing.T) {
	assert.Equal(t, "AF", web.Initials("Ana Freitas"))
	assert.Equal(t, "A", web.Initials("Ana"))
	assert.Equal(t, "AM", web.Initials("Ana Maria Freitas"))
	assert.Equal(t, "?", web.Initials(""))
	assert.Equal(t, "?", web.Initials("   "))
}

func TestStaticFS(t *testing.T) {
	staticFS, err := web.StaticFS()
	require.NoError(t, err)

	css, err := staticFS.Open("css/app.css")
	require.NoError(t, err)
	defer func() { assert.NoError(t, css.Close()) }()

	favicon, err := staticFS.Open("favicon.svg")
	require.NoError(t, err)
	defer func() { assert.NoError(t, favicon.Close()) }()

	info, err := css.Stat()
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(info.Name(), "app.css"))
}

func TestCSSFontURLsAreRelative(t *testing.T) {
	staticFS, err := web.StaticFS()
	require.NoError(t, err)

	css, err := fs.ReadFile(staticFS, "css/app.css")
	require.NoError(t, err)

	assert.Equal(t, 6, strings.Count(string(css), `url("../fonts/`))
	assert.NotContains(t, string(css), "/static/fonts/")
}

// withBuildInfo troca o ambiente e os metadados de build antes de o Renderer
// ser construído, restaurando tudo ao fim do teste.
func withBuildInfo(t *testing.T, production bool, version, buildTime string) {
	t.Helper()

	originalConfig := config.EnvironmentVariables
	originalVersion, originalBuildTime := buildinfo.Version, buildinfo.BuildTime

	t.Cleanup(func() {
		config.EnvironmentVariables = originalConfig
		buildinfo.Version = originalVersion
		buildinfo.BuildTime = originalBuildTime
	})

	config.EnvironmentVariables.Env = "dev"
	config.EnvironmentVariables.IsRelease = false

	if production {
		config.EnvironmentVariables.Env = "prod"
		config.EnvironmentVariables.IsRelease = true
	}

	buildinfo.Version = version
	buildinfo.BuildTime = buildTime
}

func TestRender_LoggedAreaShowsDevBuild(t *testing.T) {
	withBuildInfo(t, false, "", "")

	w := httptest.NewRecorder()
	view := web.NewUserView(entity.EntityUser{ID: 1, Name: "Ana", Email: "ana@example.com"})

	newRenderer(t).Render(w, http.StatusOK, "dashboard", web.PageData{
		Title: "Painel",
		User:  &view,
		CSRF:  "tok",
	})

	body := w.Body.String()
	assert.Contains(t, body, "app-footer-build")
	assert.Contains(t, body, "· dev")
	assert.NotContains(t, body, "local-time.js")
}

func TestRender_AnonymousPageHidesBuildInfo(t *testing.T) {
	withBuildInfo(t, true, "2edb78b4", "2026-12-09T12:00:00Z")

	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusOK, "login", web.PageData{
		Title:   "Entrar",
		AppName: "Cortex",
	})

	body := w.Body.String()
	assert.NotContains(t, body, "app-footer-build")
	assert.NotContains(t, body, "local-time.js")
	assert.NotContains(t, body, "2edb78b4")
}

func TestRender_LoggedAreaShowsProductionBuild(t *testing.T) {
	withBuildInfo(t, true, "2edb78b4", "2026-12-09T12:00:00Z")

	w := httptest.NewRecorder()
	view := web.NewUserView(entity.EntityUser{ID: 1, Name: "Ana", Email: "ana@example.com"})

	newRenderer(t).Render(w, http.StatusOK, "dashboard", web.PageData{
		Title: "Painel",
		User:  &view,
		CSRF:  "tok",
	})

	body := w.Body.String()
	assert.Contains(t, body, "app-footer-build")
	assert.Contains(t, body, "versão <code>2edb78b4</code>")
	assert.Contains(t, body, `datetime="2026-12-09T12:00:00Z"`)
	assert.Contains(t, body, "09/12/2026 12:00 UTC")
	assert.Contains(t, body, "js/local-time.js")
}

func TestRenderError_HidesBuildInfo(t *testing.T) {
	withBuildInfo(t, true, "2edb78b4", "2026-12-09T12:00:00Z")

	w := httptest.NewRecorder()
	newRenderer(t).RenderError(w, http.StatusNotFound)

	assert.NotContains(t, w.Body.String(), "app-footer-build")
	assert.NotContains(t, w.Body.String(), "local-time.js")
}

func TestRender_MFASetupPendingHidesAccessRail(t *testing.T) {
	w := httptest.NewRecorder()

	newRenderer(t).Render(w, http.StatusOK, "mfa_setup", web.PageData{
		Title: "Segurança",
		CSRF:  "tok",
		MFA: &web.MFAView{
			Pending:   true,
			UserName:  "Root",
			UserEmail: "root@root.com",
		},
	})

	body := w.Body.String()

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, body, "security-console is-pending")
	assert.Contains(t, body, "Falta um passo para entrar.")
	assert.NotContains(t, body, "access-rail")
	assert.NotContains(t, body, "access-account")
	assert.NotContains(t, body, "access-steps")
	assert.NotContains(t, body, "Etapas do acesso")
}

func TestRender_MFASetupLoggedKeepsProtectionRail(t *testing.T) {
	w := httptest.NewRecorder()
	view := web.NewUserView(entity.EntityUser{ID: 1, Name: "Root", Email: "root@root.com"})

	newRenderer(t).Render(w, http.StatusOK, "mfa_setup", web.PageData{
		Title: "Segurança",
		User:  &view,
		CSRF:  "tok",
		MFA: &web.MFAView{
			TOTPConfirmed: true,
			UserName:      "Root",
			UserEmail:     "root@root.com",
		},
	})

	body := w.Body.String()

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, body, "access-rail")
	assert.Contains(t, body, `aria-label="Estado da proteção"`)
	assert.Contains(t, body, "Proteção")
	assert.Contains(t, body, "access-steps")
	assert.NotContains(t, body, "access-account")
}

func TestRender_MFASetupListsCredentialsWithSyncState(t *testing.T) {
	w := httptest.NewRecorder()
	view := web.NewUserView(entity.EntityUser{ID: 1, Name: "Root", Email: "root@root.com"})
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	newRenderer(t).Render(w, http.StatusOK, "mfa_setup", web.PageData{
		Title: "Segurança",
		User:  &view,
		CSRF:  "tok",
		MFA: &web.MFAView{
			WebAuthnCount: 2,
			UserName:      "Root",
			Credentials: web.NewWebAuthnCredentialViews([]entity.WebAuthnCredentialInfo{
				{ID: 1, Provider: "Chrome no Mac", CreatedAt: created},
				{ID: 2, Provider: "Keychain do iCloud", Synced: true, CreatedAt: created, LastUsedAt: created.Add(time.Hour)},
			}),
		},
	})

	body := w.Body.String()

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, body, `aria-label="Credenciais cadastradas"`)
	assert.Contains(t, body, "Chrome no Mac")
	assert.Contains(t, body, "Somente neste dispositivo")
	assert.Contains(t, body, "Keychain do iCloud")
	assert.Contains(t, body, "Sincronizada")
	assert.Contains(t, body, "último uso em 01/12/2026 11:00")
	assert.Contains(t, body, "credential-note")
}

func TestRender_MFASetupSyncedCredentialsHideDeviceNote(t *testing.T) {
	w := httptest.NewRecorder()
	view := web.NewUserView(entity.EntityUser{ID: 1, Name: "Root", Email: "root@root.com"})

	newRenderer(t).Render(w, http.StatusOK, "mfa_setup", web.PageData{
		Title: "Segurança",
		User:  &view,
		CSRF:  "tok",
		MFA: &web.MFAView{
			WebAuthnCount: 1,
			Credentials: web.NewWebAuthnCredentialViews([]entity.WebAuthnCredentialInfo{
				{ID: 1, Provider: "Keychain do iCloud", Synced: true, CreatedAt: time.Now()},
			}),
		},
	})

	body := w.Body.String()

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, body, "Sincronizada")
	assert.NotContains(t, body, "credential-note")
	assert.NotContains(t, body, "Somente neste dispositivo")
}
