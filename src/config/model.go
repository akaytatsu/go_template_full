package config

type EnvironmentVars struct {
	// Env identifica o ambiente ("dev", "prod", ...). Junto de IsRelease,
	// alimenta IsProduction().
	Env string

	// AppName é exibido no título das páginas e no cabeçalho.
	AppName string

	LogLevel     string
	GinMode      string
	GormLogLevel string

	POSTGRES_DB          string
	POSTGRES_USER        string
	POSTGRES_PASSWORD    string
	POSTGRES_HOST        string
	POSTGRES_PORT        int
	POSTGRES_SSLMODE     string
	POSTGRES_SSLROOTCERT string

	// EMAIL_* configura o envio SMTP dos convites de ativação e dos links
	// de redefinição de senha.
	EMAIL_HOST          string
	EMAIL_HOST_USER     string
	EMAIL_HOST_PASSWORD string
	EMAIL_PORT          int
	EMAIL_USE_TLS       bool

	EMAIL_FROM string

	// AppBaseURL é a URL pública usada nos links dos e-mails. Quando vazia,
	// EmailBaseURL() usa a primeira origem permitida do WebAuthn (HTTPS em
	// produção). Nunca é derivada do header Host.
	AppBaseURL string

	DefaultAdminName       string
	DEFAULT_ADMIN_MAIL     string
	DEFAULT_ADMIN_PASSWORD string

	JWT_SECRET_KEY string

	// MFA_ENCRYPTION_KEY cifra os segredos TOTP. Em desenvolvimento, quando
	// vazia, a chave é derivada de JWT_SECRET_KEY. Em produção é obrigatória.
	MFA_ENCRYPTION_KEY string

	// MFA_TOTP_ISSUER é o emissor exibido no aplicativo autenticador.
	MFA_TOTP_ISSUER string

	// WEBAUTHN_RP_ID é o domínio (sem esquema/porta) aceito nas cerimônias.
	WEBAUTHN_RP_ID string

	// WEBAUTHN_RP_DISPLAY_NAME é o nome exibido no prompt biométrico.
	WEBAUTHN_RP_DISPLAY_NAME string

	// WEBAUTHN_RP_ORIGINS lista as origens exatas permitidas (esquema, host e
	// porta). Fica vazia quando a variável não foi definida.
	WEBAUTHN_RP_ORIGINS []string

	// webauthnRPOriginsRaw guarda o valor bruto para a Validate() reportar
	// origens inválidas em vez de descartá-las silenciosamente.
	webauthnRPOriginsRaw string

	// IsRelease vem de IS_RELEASE (aceito de forma case-insensitive).
	IsRelease bool

	// TrustedProxies lista CIDRs/IPs de proxies reversos confiáveis. Vazio
	// significa não confiar em nenhum: ClientIP() usa o endereço da conexão e
	// X-Forwarded-For é ignorado.
	TrustedProxies []string

	// CookieSecure liga a flag Secure dos cookies. Sem COOKIE_SECURE definido,
	// segue IsProduction().
	CookieSecure bool

	// cookieSecureRaw guarda o valor bruto para a Validate() reportar um
	// booleano inválido em vez de ignorá-lo silenciosamente.
	cookieSecureRaw string

	// trustedProxiesRaw guarda o valor bruto para a Validate() reportar
	// entradas inválidas.
	trustedProxiesRaw string

	// postgresPortRaw e emailPortRaw guardam os valores brutos para a
	// Validate() reportar portas não numéricas em vez de convertê-las em 0
	// silenciosamente.
	postgresPortRaw string
	emailPortRaw    string

	// emailUseTLSRaw guarda o valor bruto para a Validate() reportar um
	// booleano inválido em vez de ignorá-lo silenciosamente.
	emailUseTLSRaw string
}
