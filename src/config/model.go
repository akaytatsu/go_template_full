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

	// EMAIL_* fica reservado para fluxos futuros (recuperação de senha,
	// notificações). O login atual não envia e-mail.
	EMAIL_HOST          string
	EMAIL_HOST_USER     string
	EMAIL_HOST_PASSWORD string
	EMAIL_PORT          int

	EMAIL_FROM string

	DefaultAdminName       string
	DEFAULT_ADMIN_MAIL     string
	DEFAULT_ADMIN_PASSWORD string

	JWT_SECRET_KEY string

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
}
