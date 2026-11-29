package api

import (
	"app/api/handlers"
	"app/api/middleware"
	"app/config"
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
		r.Use(gin.Logger())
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

	staticFS, err := web.StaticFS()
	if err != nil {
		return nil, fmt.Errorf("erro ao carregar os assets estáticos: %w", err)
	}

	fileServer := http.StripPrefix("/static", http.FileServer(http.FS(staticFS)))
	r.GET("/static/*filepath", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=3600")
		fileServer.ServeHTTP(c.Writer, c.Request)
	})

	usecaseUser := usecase_user.NewService(repository.NewUserPostgres(conn))

	authHandlers := handlers.NewAuthHandlers(usecaseUser, renderer)
	dashboardHandlers := handlers.NewDashboardHandlers(renderer)
	loginLimiter := middleware.NewLoginRateLimiter(loginAttemptLimit, loginAttemptWindow)

	// LoadUser vale para todas as páginas. O CSRF é registrado por rota (e não
	// no grupo) para que o rate limiter do login rode antes dele: com o CSRF no
	// grupo, um POST sem token seria barrado antes de contar a tentativa.
	html := r.Group("/")
	html.Use(middleware.LoadUser(usecaseUser))

	csrf := middleware.CSRF(renderer)

	html.GET("/", csrf, authHandlers.Root)
	html.GET("/login", csrf, authHandlers.LoginPage)
	html.POST("/login", loginLimiter.Middleware(renderer), csrf, authHandlers.LoginSubmit)
	html.GET("/dashboard", middleware.RequireAuth(), csrf, dashboardHandlers.Dashboard)
	html.POST("/logout", middleware.RequireAuth(), csrf, authHandlers.Logout)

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
