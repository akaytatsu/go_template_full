package api

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/config"
	"app/infrastructure/mailer"
	"app/infrastructure/repository"
	"app/web"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	custom_logger "app/pkg/logger"

	usecase_account "app/usecase/account"
	usecase_mfa "app/usecase/mfa"
	usecase_user "app/usecase/user"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	defaultPort = "8080"

	// readHeaderTimeout limita quanto tempo um cliente pode levar para enviar
	// os headers, mitigando Slowloris (gosec G112).
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 120 * time.Second

	// shutdownTimeout é quanto esperamos as requisições em voo terminarem.
	shutdownTimeout = 15 * time.Second

	healthcheckTimeout = 5 * time.Second

	// maxRequestBodyBytes limita o corpo de qualquer requisição a 1 MiB.
	maxRequestBodyBytes = 1 << 20
	// maxHeaderBytes limita o tamanho dos headers aceitos pelo servidor.
	maxHeaderBytes = 1 << 20

	loginAttemptLimit  = 10
	loginAttemptWindow = time.Minute

	// mfaAttemptLimit cobre os POSTs de TOTP; webAuthnAttemptLimit é mais
	// folgado porque cada cerimônia usa dois round-trips.
	mfaAttemptLimit      = 10
	webAuthnAttemptLimit = 20
)

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}

	return defaultPort
}

// routerMode escolhe o modo do Gin. Em produção o debug é forçado a release;
// o modo test dos testes continua valendo.
func routerMode() string {
	if config.IsProduction() {
		return gin.ReleaseMode
	}

	switch config.EnvironmentVariables.GinMode {
	case gin.DebugMode, gin.TestMode, gin.ReleaseMode:
		return config.EnvironmentVariables.GinMode
	default:
		return gin.ReleaseMode
	}
}

// NewRouter monta o roteador HTML. A aplicação não expõe API JSON: as rotas são
// páginas, assets estáticos e /health.
func NewRouter(conn *gorm.DB) (*gin.Engine, error) {
	gin.SetMode(routerMode())

	renderer, err := web.NewRenderer()
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar os templates: %w", err)
	}

	r := gin.New()
	r.HandleMethodNotAllowed = true

	// Proxies não são confiáveis por padrão: sem TRUSTED_PROXIES, ClientIP()
	// usa o endereço da conexão e X-Forwarded-For é ignorado.
	if err := r.SetTrustedProxies(config.EnvironmentVariables.TrustedProxies); err != nil {
		return nil, fmt.Errorf("TRUSTED_PROXIES inválido: %w", err)
	}

	if config.EnvironmentVariables.GinMode == gin.DebugMode ||
		custom_logger.ShouldLogLevel(config.EnvironmentVariables.LogLevel, "INFO") {
		// Os links de conta carregam o token na query do GET; o access log não
		// pode guardar esse segredo.
		r.Use(gin.LoggerWithConfig(gin.LoggerConfig{
			SkipPaths: []string{"/activate", "/reset-password"},
		}))
	}

	// Recovery customizado: loga o panic e devolve a página 500 estática, sem
	// stack trace para o cliente.
	r.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		log.Printf("panic recuperado: %v", recovered)

		// Se a resposta já começou a ser escrita, uma segunda página só
		// corromperia o corpo; nesse caso apenas encerramos a requisição.
		if !c.Writer.Written() {
			renderer.RenderError(c.Writer, http.StatusInternalServerError)
		}

		c.Abort()
	}))

	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.BodyLimit(maxRequestBodyBytes))

	r.NoRoute(func(c *gin.Context) {
		renderer.RenderError(c.Writer, http.StatusNotFound)
	})
	r.NoMethod(func(c *gin.Context) {
		renderer.RenderError(c.Writer, http.StatusMethodNotAllowed)
	})

	// Health check mínimo, em texto, fora de autenticação/CSRF. O HEALTHCHECK
	// do Docker usa este endpoint.
	r.GET("/health", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	version, err := web.StaticVersion()
	if err != nil {
		return nil, fmt.Errorf("erro ao calcular a versão dos assets estáticos: %w", err)
	}

	staticFS, err := web.StaticFS()
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar os assets estáticos: %w", err)
	}

	staticHandler := newStaticHandler(version, staticFS)
	r.GET("/static/:hash/*filepath", staticHandler)
	r.HEAD("/static/:hash/*filepath", staticHandler)

	repo := repository.NewUserPostgres(conn)
	usecaseUser := usecase_user.NewService(repo)

	emailRenderer, err := web.NewEmailRenderer()
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar os templates de e-mail: %w", err)
	}

	notifier := mailer.NewNotifier(
		emailRenderer,
		mailer.NewMailer(mailer.ConfigFromEnvironment()),
		config.EnvironmentVariables.AppName,
	)

	usecaseAccount := usecase_account.NewService(repo, notifier, usecase_account.Config{
		BaseURL: config.EmailBaseURL(),
	})

	rpID, rpName, rpOrigins := config.WebAuthnSettings()

	encryptionKey := config.EnvironmentVariables.MFA_ENCRYPTION_KEY
	if encryptionKey == "" {
		encryptionKey = config.EnvironmentVariables.JWT_SECRET_KEY
	}

	// Sem banco (testes que chamam NewRouter(nil)) e sem segredo configurado,
	// usa-se um material local para que as rotas possam ser montadas. O boot
	// real sempre passa por config.Validate, que exige JWT_SECRET_KEY.
	if encryptionKey == "" && conn == nil {
		encryptionKey = "test-only-insecure-mfa-encryption-key-32chars"
	}

	usecaseMFA, err := usecase_mfa.NewService(repository.NewMFAPostgres(conn), usecaseUser, usecase_mfa.Config{
		EncryptionKey:     encryptionKey,
		TOTPIssuer:        config.TOTPIssuer(),
		WebAuthnRPID:      rpID,
		WebAuthnRPName:    rpName,
		WebAuthnRPOrigins: rpOrigins,
	})
	if err != nil {
		return nil, fmt.Errorf("erro ao configurar o MFA: %w", err)
	}

	authHandlers := handlers.NewAuthHandlers(usecaseUser, usecaseMFA, renderer)
	dashboardHandlers := handlers.NewDashboardHandlers(usecaseMFA, renderer)
	mfaHandlers := handlers.NewMFAHandlers(usecaseMFA, renderer)
	adminHandlers := handlers.NewAdminHandlers(usecaseUser, usecaseAccount, usecaseMFA, renderer)
	accountHandlers := handlers.NewAccountHandlers(usecaseAccount, usecaseMFA, renderer)

	loginLimiter := middleware.NewLoginRateLimiter(loginAttemptLimit, loginAttemptWindow)
	mfaLimiter := middleware.NewLoginRateLimiter(mfaAttemptLimit, loginAttemptWindow)
	webAuthnLimiter := middleware.NewLoginRateLimiter(webAuthnAttemptLimit, loginAttemptWindow)
	accountLimiter := middleware.NewLoginRateLimiter(loginAttemptLimit, loginAttemptWindow)

	requireMFAStage := middleware.RequireMFAStage(usecaseUser, usecaseMFA)
	requireMFAStageJSON := middleware.RequireMFAStageJSON(usecaseUser, usecaseMFA)
	requireMFAVerified := middleware.RequireMFAVerified(usecaseMFA)
	requirePasswordChangeStage := middleware.RequirePasswordChangeStage(usecaseUser)

	// LoadUser vale para todas as páginas. O CSRF é registrado por rota (e não
	// no grupo) para que o rate limiter do login rode antes dele: com o CSRF no
	// grupo, um POST sem token seria barrado antes de contar a tentativa.
	html := r.Group("/")
	html.Use(middleware.LoadUser(usecaseUser))

	csrf := middleware.CSRF(renderer)
	csrfJSON := middleware.CSRFJSON(renderer)
	webAuthnLimit := webAuthnLimiter.MiddlewareJSON("webauthn")

	html.GET("/", csrf, authHandlers.Root)
	html.GET("/login", csrf, authHandlers.LoginPage)
	html.POST("/login", loginLimiter.Middleware(renderer), csrf, authHandlers.LoginSubmit)
	html.POST("/logout", middleware.RequireAuth(), csrf, authHandlers.Logout)

	// Links de conta: o GET valida sem consumir; o POST consome o token. O
	// token viaja no campo oculto do formulário, nunca na URL do POST.
	html.GET("/activate", csrf, accountHandlers.ActivatePage)
	html.POST("/activate", accountLimiter.Middleware(renderer), csrf, accountHandlers.ActivateSubmit)
	html.GET("/reset-password", csrf, accountHandlers.ResetPasswordPage)
	html.POST("/reset-password", accountLimiter.Middleware(renderer), csrf, accountHandlers.ResetPasswordSubmit)

	// Troca obrigatória antes do MFA quando o login usou senha temporária.
	html.GET("/password/change", requirePasswordChangeStage, csrf, accountHandlers.ChangePasswordPage)
	html.POST("/password/change", accountLimiter.Middleware(renderer), requirePasswordChangeStage, csrf, accountHandlers.ChangePasswordSubmit)

	// O fluxo pendente não tem sessão, então /mfa/* não fica atrás de
	// RequireAuth. O token pendente (cookie `mfa`) é validado pelo estágio.
	html.GET("/mfa/setup", requireMFAStage, csrf, mfaHandlers.SetupPage)
	html.GET("/mfa/verify", requireMFAStage, csrf, mfaHandlers.VerifyPage)
	html.GET("/mfa/totp/setup", requireMFAStage, csrf, mfaHandlers.TOTPSetupPage)
	html.GET("/mfa/totp/qr", requireMFAStage, mfaHandlers.TOTPQR)
	html.POST("/mfa/totp/confirm", requireMFAStage, mfaLimiter.Middleware(renderer), csrf, mfaHandlers.TOTPConfirm)
	html.POST("/mfa/verify/totp", requireMFAStage, mfaLimiter.Middleware(renderer), csrf, mfaHandlers.VerifyTOTP)

	// Exceção deliberada ao "sem API JSON": navigator.credentials é
	// assíncrono. São same-origin, com CSRF e sem dados de usuário na resposta.
	html.POST("/webauthn/login/begin", webAuthnLimit, csrfJSON, mfaHandlers.WebAuthnLoginBegin)
	html.POST("/webauthn/login/finish", webAuthnLimit, csrfJSON, mfaHandlers.WebAuthnLoginFinish)
	html.POST("/mfa/webauthn/register/begin", webAuthnLimit, requireMFAStageJSON, csrfJSON, mfaHandlers.WebAuthnRegisterBegin)
	html.POST("/mfa/webauthn/register/finish", webAuthnLimit, requireMFAStageJSON, csrfJSON, mfaHandlers.WebAuthnRegisterFinish)
	html.POST("/mfa/webauthn/verify/begin", webAuthnLimit, requireMFAStageJSON, csrfJSON, mfaHandlers.WebAuthnVerifyBegin)
	html.POST("/mfa/webauthn/verify/finish", webAuthnLimit, requireMFAStageJSON, csrfJSON, mfaHandlers.WebAuthnVerifyFinish)

	html.GET("/dashboard", middleware.RequireAuth(), requireMFAVerified, csrf, dashboardHandlers.Dashboard)

	// Troca voluntária de senha de quem já está logado com MFA. Pede a senha
	// atual; o rate limiter conta as tentativas erradas.
	html.GET("/account/password", middleware.RequireAuth(), requireMFAVerified, csrf, accountHandlers.OwnPasswordPage)
	html.POST("/account/password", accountLimiter.Middleware(renderer), middleware.RequireAuth(), requireMFAVerified, csrf, accountHandlers.OwnPasswordSubmit)

	// Área administrativa: todas as rotas exigem sessão verificada por MFA,
	// papel de administrador e CSRF.
	admin := html.Group(
		"/admin/users",
		middleware.RequireAuth(),
		requireMFAVerified,
		middleware.RequireAdmin(renderer),
		csrf,
	)

	admin.GET("", adminHandlers.UsersPage)
	admin.GET("/new", adminHandlers.NewUserPage)
	admin.POST("", adminHandlers.CreateUser)

	admin.GET("/:id", adminHandlers.UserDetailPage)
	admin.GET("/:id/edit", adminHandlers.EditUserPage)
	admin.POST("/:id/edit", adminHandlers.UpdateUser)

	admin.GET("/:id/deactivate", adminHandlers.DeactivateConfirmPage)
	admin.POST("/:id/deactivate", adminHandlers.DeactivateUser)
	admin.POST("/:id/activate", adminHandlers.ActivateUser)

	admin.GET("/:id/delete", adminHandlers.DeleteConfirmPage)
	admin.POST("/:id/delete", adminHandlers.DeleteUser)

	admin.GET("/:id/password", adminHandlers.PasswordConfirmPage)
	admin.POST("/:id/password", adminHandlers.GeneratePassword)

	admin.GET("/:id/password-email", adminHandlers.PasswordEmailConfirmPage)
	admin.POST("/:id/password-email", adminHandlers.SendPasswordResetEmail)
	admin.POST("/:id/activation/resend", adminHandlers.ResendActivation)

	admin.GET("/:id/mfa/reset", adminHandlers.ResetConfirmPage)
	admin.POST("/:id/mfa/reset", adminHandlers.Reset)

	return r, nil
}

// SetupRouters monta o router sobre uma conexão já estabelecida.
func SetupRouters(conn *gorm.DB) (*gin.Engine, error) {
	return NewRouter(conn)
}

// StartWebServer sobe o servidor HTTP e bloqueia até o context ser cancelado,
// quando faz o shutdown ordenado.
func StartWebServer(ctx context.Context, conn *gorm.DB) error {
	r, err := NewRouter(conn)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort("", port()),
		Handler:           r,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}

	serverErr := make(chan error, 1)

	go func() {
		log.Printf("servidor http escutando em %s", srv.Addr)

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}

		serverErr <- nil
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		log.Println("sinal recebido, encerrando o servidor http...")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		return srv.Shutdown(shutdownCtx)
	}
}

// Healthcheck bate no endpoint /health da instância local. Usado pela flag
// -healthcheck do binário, que é o que o HEALTHCHECK do Dockerfile invoca.
func Healthcheck() error {
	ctx, cancel := context.WithTimeout(context.Background(), healthcheckTimeout)
	defer cancel()

	url := fmt.Sprintf("http://localhost:%s/health", port())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	//nolint:errcheck // corpo do healthcheck é descartado; erro de Close não é acionável
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status inesperado: %d", resp.StatusCode)
	}

	return nil
}
