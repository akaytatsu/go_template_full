package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

var (
	EnvironmentVariables EnvironmentVars

	// ErrMissingJWTSecretKey indica que a aplicação subiu sem material de
	// assinatura JWT. Sem esse erro, qualquer token forjado com um segredo
	// conhecido seria aceito.
	ErrMissingJWTSecretKey = errors.New("JWT_SECRET_KEY must be set")

	// ErrWeakJWTSecretKey indica um segredo curto ou um placeholder conhecido.
	ErrWeakJWTSecretKey = errors.New("JWT_SECRET_KEY is too weak: use at least 32 random characters")

	// ErrDebugModeInProduction impede subir o Gin em debug num ambiente de
	// produção, onde o modo expõe rotas e detalhes internos.
	ErrDebugModeInProduction = errors.New("GIN_MODE=debug is not allowed in production")

	// ErrWeakDefaultAdminPassword rejeita senhas de exemplo em produção.
	ErrWeakDefaultAdminPassword = errors.New("DEFAULT_ADMIN_PASSWORD is too weak for production")

	// ErrInvalidTrustedProxies indica uma entrada que não é IP nem CIDR.
	ErrInvalidTrustedProxies = errors.New("TRUSTED_PROXIES contains an invalid IP or CIDR")

	// ErrInvalidCookieSecure indica um COOKIE_SECURE que não é booleano.
	ErrInvalidCookieSecure = errors.New("COOKIE_SECURE must be a boolean")

	// ErrInvalidPort indica uma porta que não é numérica.
	ErrInvalidPort = errors.New("port must be a number")

	// ErrMissingMFAKey indica que a produção subiu sem MFA_ENCRYPTION_KEY.
	ErrMissingMFAKey = errors.New("MFA_ENCRYPTION_KEY must be set in production")

	// ErrWeakMFAKey indica uma chave MFA curta ou um placeholder conhecido.
	ErrWeakMFAKey = errors.New("MFA_ENCRYPTION_KEY is too weak: use at least 32 random characters")

	// ErrInvalidTOTPIssuer indica um emissor TOTP vazio.
	ErrInvalidTOTPIssuer = errors.New("MFA_TOTP_ISSUER must not be empty")

	// ErrMissingWebAuthnRPID indica que a produção subiu sem WEBAUTHN_RP_ID.
	ErrMissingWebAuthnRPID = errors.New("WEBAUTHN_RP_ID must be set in production")

	// ErrInvalidWebAuthnRPID indica um RP ID com esquema, porta ou caminho.
	ErrInvalidWebAuthnRPID = errors.New("WEBAUTHN_RP_ID must be a domain only (no scheme, port or path)")

	// ErrMissingWebAuthnOrigins indica que a produção subiu sem origens.
	ErrMissingWebAuthnOrigins = errors.New("WEBAUTHN_RP_ORIGINS must be set in production")

	// ErrInvalidWebAuthnOrigin indica uma origem malformada, com caminho/query,
	// sem HTTPS em produção ou fora do domínio do RP ID.
	ErrInvalidWebAuthnOrigin = errors.New("WEBAUTHN_RP_ORIGINS contains an invalid origin")

	// ErrInvalidEmailTLS indica um EMAIL_USE_TLS que não é booleano.
	ErrInvalidEmailTLS = errors.New("EMAIL_USE_TLS must be a boolean")

	// ErrInvalidEmailPort indica uma porta de e-mail fora de 1..65535.
	ErrInvalidEmailPort = errors.New("EMAIL_PORT must be between 1 and 65535")

	// ErrMissingEmailHost indica que a produção subiu sem servidor SMTP.
	ErrMissingEmailHost = errors.New("EMAIL_HOST must be set in production")

	// ErrMissingEmailFrom indica que o remetente não foi configurado.
	ErrMissingEmailFrom = errors.New("EMAIL_FROM must be set when EMAIL_HOST is set")

	// ErrInvalidEmailFrom indica um remetente que não é um endereço válido.
	ErrInvalidEmailFrom = errors.New("EMAIL_FROM is not a valid address")

	// ErrInsecureEmailTLS impede enviar credenciais e links por SMTP sem TLS
	// em produção.
	ErrInsecureEmailTLS = errors.New("EMAIL_USE_TLS must be true in production")

	// ErrIncompleteEmailAuth indica usuário e senha SMTP incompletos.
	ErrIncompleteEmailAuth = errors.New("EMAIL_HOST_USER and EMAIL_HOST_PASSWORD must be set together")

	// ErrInvalidBaseURL indica uma APP_BASE_URL sem esquema/host, com caminho,
	// query, fragmento ou usuário, ou sem HTTPS em produção.
	ErrInvalidBaseURL = errors.New("APP_BASE_URL is invalid")
)

// jwtSecretMinLength é o tamanho mínimo aceito para o segredo HS256. Abaixo
// disso a chave tem entropia insuficiente para resistir a força bruta offline.
const jwtSecretMinLength = 32

// Defaults de desenvolvimento do WebAuthn. `localhost` é um contexto seguro
// mesmo sobre HTTP; qualquer outro host exige HTTPS e RP ID correspondente.
const (
	defaultWebAuthnRPID      = "localhost"
	defaultWebAuthnRPOrigin  = "http://localhost:8080"
	defaultWebAuthnRPDisplay = "Go Template"
)

// weakJWTSecrets são placeholders conhecidos que nunca podem assinar tokens.
var weakJWTSecrets = map[string]struct{}{
	"your-jwt-secret-key-here": {},
	"change-me":                {},
	"changeme":                 {},
	"dev-only-insecure-secret-change-me-32chars": {},
	"secret": {},
}

// weakMFAKeys são placeholders conhecidos que nunca podem cifrar segredos em
// produção.
var weakMFAKeys = map[string]struct{}{
	"your-mfa-encryption-key-here": {},
	"change-me":                    {},
	"changeme":                     {},
	"dev-only-insecure-mfa-key-change-me-32char": {},
	"secret": {},
}

// weakAdminPasswords são senhas de exemplo que não podem ir para produção.
var weakAdminPasswords = map[string]struct{}{
	"admin123":     {},
	"changeme":     {},
	"password":     {},
	"changeme123!": {},
}

func ReadEnvironmentVars() {
	EnvironmentVariables = EnvironmentVars{}

	EnvironmentVariables.Env = strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	EnvironmentVariables.IsRelease = readBool("IS_RELEASE", false)
	EnvironmentVariables.AppName = getEnvOrDefault("APP_NAME", "Go Template")

	// Logging configuration
	LogLevel := getEnvOrDefault("LOG_LEVEL", "INFO")
	GinMode := getEnvOrDefault("GIN_MODE", "release")
	GormLogLevel := getEnvOrDefault("GORM_LOG_LEVEL", "WARN")

	EnvironmentVariables.LogLevel = strings.ToUpper(LogLevel)
	EnvironmentVariables.GinMode = strings.ToLower(GinMode)
	EnvironmentVariables.GormLogLevel = strings.ToUpper(GormLogLevel)

	// Read environment variables
	EnvironmentVariables.POSTGRES_DB = os.Getenv("POSTGRES_DB")
	EnvironmentVariables.POSTGRES_USER = os.Getenv("POSTGRES_USER")
	EnvironmentVariables.POSTGRES_PASSWORD = os.Getenv("POSTGRES_PASSWORD")
	EnvironmentVariables.POSTGRES_HOST = os.Getenv("POSTGRES_HOST")
	EnvironmentVariables.postgresPortRaw = os.Getenv("POSTGRES_PORT")
	EnvironmentVariables.POSTGRES_PORT = parsePort(EnvironmentVariables.postgresPortRaw)
	EnvironmentVariables.POSTGRES_SSLMODE = getEnvOrDefault("POSTGRES_SSLMODE", defaultPostgresSSLMode())
	EnvironmentVariables.POSTGRES_SSLROOTCERT = os.Getenv("POSTGRES_SSLROOTCERT")

	EnvironmentVariables.EMAIL_HOST = os.Getenv("EMAIL_HOST")
	EnvironmentVariables.EMAIL_HOST_USER = os.Getenv("EMAIL_HOST_USER")
	EnvironmentVariables.EMAIL_HOST_PASSWORD = os.Getenv("EMAIL_HOST_PASSWORD")
	EnvironmentVariables.emailUseTLSRaw = strings.TrimSpace(os.Getenv("EMAIL_USE_TLS"))
	EnvironmentVariables.EMAIL_USE_TLS = readBool("EMAIL_USE_TLS", false)
	EnvironmentVariables.emailPortRaw = strings.TrimSpace(os.Getenv("EMAIL_PORT"))
	if EnvironmentVariables.emailPortRaw == "" {
		EnvironmentVariables.EMAIL_PORT = defaultEmailPort()
	} else {
		EnvironmentVariables.EMAIL_PORT = parsePort(EnvironmentVariables.emailPortRaw)
	}

	EnvironmentVariables.EMAIL_FROM = os.Getenv("EMAIL_FROM")
	EnvironmentVariables.AppBaseURL = strings.TrimSpace(os.Getenv("APP_BASE_URL"))

	EnvironmentVariables.DefaultAdminName = getEnvOrDefault("DEFAULT_ADMIN_NAME", "Administrator")
	EnvironmentVariables.DEFAULT_ADMIN_MAIL = os.Getenv("DEFAULT_ADMIN_MAIL")
	EnvironmentVariables.DEFAULT_ADMIN_PASSWORD = os.Getenv("DEFAULT_ADMIN_PASSWORD")

	// Sem valor padrão: um segredo embutido no código permitiria forjar tokens
	// contra qualquer deployment que esquecesse a variável.
	EnvironmentVariables.JWT_SECRET_KEY = os.Getenv("JWT_SECRET_KEY")

	EnvironmentVariables.MFA_ENCRYPTION_KEY = strings.TrimSpace(os.Getenv("MFA_ENCRYPTION_KEY"))
	EnvironmentVariables.MFA_TOTP_ISSUER = getEnvOrDefault("MFA_TOTP_ISSUER", EnvironmentVariables.AppName)
	EnvironmentVariables.WEBAUTHN_RP_ID = strings.TrimSpace(os.Getenv("WEBAUTHN_RP_ID"))
	EnvironmentVariables.WEBAUTHN_RP_DISPLAY_NAME = getEnvOrDefault("WEBAUTHN_RP_DISPLAY_NAME", EnvironmentVariables.AppName)
	readWebAuthnOrigins()

	readTrustedProxies()
	readCookieSecure()
}

// readWebAuthnOrigins separa WEBAUTHN_RP_ORIGINS por vírgula, descartando
// espaços e entradas vazias.
func readWebAuthnOrigins() {
	raw := strings.TrimSpace(os.Getenv("WEBAUTHN_RP_ORIGINS"))
	EnvironmentVariables.webauthnRPOriginsRaw = raw

	if raw == "" {
		EnvironmentVariables.WEBAUTHN_RP_ORIGINS = nil
		return
	}

	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			origins = append(origins, part)
		}
	}

	EnvironmentVariables.WEBAUTHN_RP_ORIGINS = origins
}

// readTrustedProxies separa TRUSTED_PROXIES por vírgula, descartando espaços e
// entradas vazias.
func readTrustedProxies() {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	EnvironmentVariables.trustedProxiesRaw = raw

	if raw == "" {
		EnvironmentVariables.TrustedProxies = nil
		return
	}

	parts := strings.Split(raw, ",")
	proxies := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			proxies = append(proxies, part)
		}
	}

	EnvironmentVariables.TrustedProxies = proxies
}

// readCookieSecure aplica COOKIE_SECURE quando definido; senão usa
// IsProduction(). Valores inválidos são registrados para Validate().
func readCookieSecure() {
	raw := strings.TrimSpace(os.Getenv("COOKIE_SECURE"))
	EnvironmentVariables.cookieSecureRaw = raw

	if raw == "" {
		EnvironmentVariables.CookieSecure = IsProduction()
		return
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		EnvironmentVariables.CookieSecure = IsProduction()
		return
	}

	EnvironmentVariables.CookieSecure = value
}

// defaultPostgresSSLMode exige TLS em produção. O compose de desenvolvimento
// sobe um Postgres sem TLS, então fora de produção o padrão continua disable.
// POSTGRES_SSLMODE, quando definido, sempre vence.
func defaultPostgresSSLMode() string {
	if IsProduction() {
		return "require"
	}

	return "disable"
}

// defaultEmailPort usa as portas convencionais de submissão quando EMAIL_PORT
// não foi informado: 587 com STARTTLS e 25 sem TLS.
func defaultEmailPort() int {
	if EnvironmentVariables.EMAIL_USE_TLS {
		return 587
	}

	return 25
}

// validateEmailPort confere o valor bruto da porta de e-mail. Vazio continua
// permitido: o default é aplicado em ReadEnvironmentVars.
func validateEmailPort(raw string) error {
	if raw == "" {
		return nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil {
		return fmt.Errorf("%w: EMAIL_PORT", ErrInvalidPort)
	}

	if port < 1 || port > 65535 {
		return fmt.Errorf("%w: %d", ErrInvalidEmailPort, port)
	}

	return nil
}

// validateEmailSettings exige um remetente válido sempre que houver servidor,
// credenciais completas e, em produção, SMTP autenticado por STARTTLS.
func validateEmailSettings(e EnvironmentVars) error {
	user := strings.TrimSpace(e.EMAIL_HOST_USER)
	password := e.EMAIL_HOST_PASSWORD

	if (user == "") != (password == "") {
		return ErrIncompleteEmailAuth
	}

	host := strings.TrimSpace(e.EMAIL_HOST)
	if host == "" {
		if IsProduction() {
			return ErrMissingEmailHost
		}

		return nil
	}

	from := strings.TrimSpace(e.EMAIL_FROM)
	if from == "" {
		return ErrMissingEmailFrom
	}

	if _, err := mail.ParseAddress(from); err != nil {
		return ErrInvalidEmailFrom
	}

	if IsProduction() && !e.EMAIL_USE_TLS {
		return ErrInsecureEmailTLS
	}

	return nil
}

// validateAppBaseURL aceita apenas uma origem http(s), sem caminho, query,
// fragmento ou usuário. Em produção exige HTTPS.
func validateAppBaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ErrInvalidBaseURL
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ErrInvalidBaseURL
	}

	if parsed.Path != "" && parsed.Path != "/" {
		return ErrInvalidBaseURL
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return ErrInvalidBaseURL
	}

	if IsProduction() && parsed.Scheme != "https" {
		return ErrInvalidBaseURL
	}

	return nil
}

// EmailBaseURL devolve a origem pública usada nos links dos e-mails. Quando
// APP_BASE_URL não foi definida, reaproveita a primeira origem do WebAuthn, que
// já é validada (e HTTPS em produção). Nunca deriva do header Host.
func EmailBaseURL() string {
	if base := strings.TrimSpace(EnvironmentVariables.AppBaseURL); base != "" {
		return strings.TrimRight(base, "/")
	}

	_, _, origins := WebAuthnSettings()
	if len(origins) > 0 {
		return strings.TrimRight(origins[0], "/")
	}

	return defaultWebAuthnRPOrigin
}

// IsProduction aceita o release explícito ou ENV=prod (case-insensitive). O
// sample traz IS_RELEASE=false, então sem esta segunda checagem o compose de
// produção cairia no padrão sem TLS.
func IsProduction() bool {
	return EnvironmentVariables.IsRelease || strings.EqualFold(EnvironmentVariables.Env, "prod")
}

// Validate rejeita configurações que não podem subir com segurança. Chamado
// pelo main depois de ReadEnvironmentVars.
func (e EnvironmentVars) Validate() error {
	secret := strings.TrimSpace(e.JWT_SECRET_KEY)
	if secret == "" {
		return ErrMissingJWTSecretKey
	}

	if len(secret) < jwtSecretMinLength {
		return ErrWeakJWTSecretKey
	}

	// Placeholders conhecidos são fatais em produção. Em desenvolvimento o
	// sample usa um valor explicitamente inseguro para não esconder o problema.
	if IsProduction() {
		if _, weak := weakJWTSecrets[strings.ToLower(secret)]; weak {
			return ErrWeakJWTSecretKey
		}
	}

	if e.cookieSecureRaw != "" {
		if _, err := strconv.ParseBool(e.cookieSecureRaw); err != nil {
			return ErrInvalidCookieSecure
		}
	}

	if err := validatePort(e.postgresPortRaw); err != nil {
		return fmt.Errorf("%w: POSTGRES_PORT", err)
	}

	if e.emailUseTLSRaw != "" {
		if _, err := strconv.ParseBool(e.emailUseTLSRaw); err != nil {
			return ErrInvalidEmailTLS
		}
	}

	if err := validateEmailPort(e.emailPortRaw); err != nil {
		return err
	}

	if err := validateAppBaseURL(e.AppBaseURL); err != nil {
		return err
	}

	if err := validateEmailSettings(e); err != nil {
		return err
	}

	for _, proxy := range e.TrustedProxies {
		if net.ParseIP(proxy) == nil {
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				return fmt.Errorf("%w: %q", ErrInvalidTrustedProxies, proxy)
			}
		}
	}

	if err := validateMFASettings(e); err != nil {
		return err
	}

	if !IsProduction() {
		return nil
	}

	if strings.EqualFold(e.GinMode, "debug") {
		return ErrDebugModeInProduction
	}

	if password := e.DEFAULT_ADMIN_PASSWORD; password != "" {
		if len(password) < 12 {
			return ErrWeakDefaultAdminPassword
		}

		if _, weak := weakAdminPasswords[strings.ToLower(password)]; weak {
			return ErrWeakDefaultAdminPassword
		}
	}

	return nil
}

// validateMFASettings confere as variáveis de MFA/WebAuthn. Fora de produção
// os defaults cobrem omissões; em produção as três configurações são
// obrigatórias.
func validateMFASettings(e EnvironmentVars) (err error) {
	if strings.TrimSpace(e.MFA_TOTP_ISSUER) == "" {
		return ErrInvalidTOTPIssuer
	}

	production := IsProduction()
	rpID := strings.TrimSpace(e.WEBAUTHN_RP_ID)
	origins := e.WEBAUTHN_RP_ORIGINS

	if production {
		key := strings.TrimSpace(e.MFA_ENCRYPTION_KEY)
		switch {
		case key == "":
			return ErrMissingMFAKey
		case len(key) < jwtSecretMinLength:
			return ErrWeakMFAKey
		}

		if _, weak := weakMFAKeys[strings.ToLower(key)]; weak {
			return ErrWeakMFAKey
		}

		if rpID == "" {
			return ErrMissingWebAuthnRPID
		}

		if len(origins) == 0 {
			return ErrMissingWebAuthnOrigins
		}
	}

	if rpID == "" {
		rpID = defaultWebAuthnRPID
	}

	if err := validateRPID(rpID); err != nil {
		return err
	}

	if len(origins) == 0 {
		origins = []string{defaultWebAuthnRPOrigin}
	}

	for _, origin := range origins {
		if production && !strings.HasPrefix(strings.ToLower(origin), "https://") {
			return fmt.Errorf("%w: %q", ErrInvalidWebAuthnOrigin, origin)
		}

		if err := validateWebAuthnOrigin(origin, rpID); err != nil {
			return fmt.Errorf("%w: %q", ErrInvalidWebAuthnOrigin, origin)
		}
	}

	return nil
}

// validateRPID rejeita um RP ID que carregue esquema, porta, caminho ou
// qualquer coisa além de um domínio.
func validateRPID(rpID string) error {
	if strings.ContainsAny(rpID, "/:@?#") || strings.Contains(rpID, " ") {
		return ErrInvalidWebAuthnRPID
	}

	if net.ParseIP(rpID) != nil {
		return ErrInvalidWebAuthnRPID
	}

	if !strings.Contains(rpID, ".") && rpID != "localhost" {
		return ErrInvalidWebAuthnRPID
	}

	return nil
}

// validateWebAuthnOrigin exige esquema http(s), host sem caminho/query e host
// igual ao RP ID ou subdomínio dele.
func validateWebAuthnOrigin(origin, rpID string) error {
	if strings.HasSuffix(origin, "/") {
		return ErrInvalidWebAuthnOrigin
	}

	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ErrInvalidWebAuthnOrigin
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ErrInvalidWebAuthnOrigin
	}

	if parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return ErrInvalidWebAuthnOrigin
	}

	host := parsed.Hostname()
	if host != rpID && !strings.HasSuffix(host, "."+rpID) {
		return ErrInvalidWebAuthnOrigin
	}

	return nil
}

// WebAuthnSettings devolve RP ID, nome e origens com os defaults de
// desenvolvimento. Existe para que api.NewRouter(nil) funcione em testes que
// não chamam ReadEnvironmentVars.
func WebAuthnSettings() (rpID, displayName string, origins []string) {
	rpID = strings.TrimSpace(EnvironmentVariables.WEBAUTHN_RP_ID)
	if rpID == "" {
		rpID = defaultWebAuthnRPID
	}

	displayName = strings.TrimSpace(EnvironmentVariables.WEBAUTHN_RP_DISPLAY_NAME)
	if displayName == "" {
		displayName = strings.TrimSpace(EnvironmentVariables.AppName)
	}

	if displayName == "" {
		displayName = defaultWebAuthnRPDisplay
	}

	origins = EnvironmentVariables.WEBAUTHN_RP_ORIGINS
	if len(origins) == 0 {
		origins = []string{defaultWebAuthnRPOrigin}
	}

	return rpID, displayName, origins
}

// TOTPIssuer devolve o emissor configurado, com fallback seguro para testes.
func TOTPIssuer() string {
	if issuer := strings.TrimSpace(EnvironmentVariables.MFA_TOTP_ISSUER); issuer != "" {
		return issuer
	}

	return getAppName()
}

func getAppName() string {
	if name := strings.TrimSpace(EnvironmentVariables.AppName); name != "" {
		return name
	}

	return defaultWebAuthnRPDisplay
}

// parsePort converte a porta; valor inválido vira 0 e é rejeitado por
// Validate(), que devolve ErrInvalidPort com o nome da variável.
func parsePort(raw string) int {
	port, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}

	return port
}

// validatePort rejeita um valor não vazio que não seja numérico. Vazio continua
// permitido: as portas são opcionais fora dos fluxos que as usam.
func validatePort(raw string) error {
	if raw == "" {
		return nil
	}

	if _, err := strconv.Atoi(raw); err != nil {
		return ErrInvalidPort
	}

	return nil
}

// readBool aceita true/1/yes/on e false/0/no/off (case-insensitive). Valores
// desconhecidos caem no default, evitando que "TRUE" ou "1" fossem lidos como
// false.
func readBool(key string, defaultValue bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if raw == "" {
		return defaultValue
	}

	switch raw {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return defaultValue
	}
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return defaultValue
}
