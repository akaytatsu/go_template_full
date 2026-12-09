package middleware

import (
	"app/web"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	defaultLoginAttemptLimit  = 10
	defaultLoginAttemptWindow = time.Minute

	// maxLoginLimiterEntries limita o tamanho do mapa de IPs. Ao atingir o
	// teto, as janelas expiradas são descartadas; se ainda estiver cheio, a
	// entrada com reset mais antigo é removida antes da inserção.
	maxLoginLimiterEntries = 10_000
)

type attemptWindow struct {
	count int
	reset time.Time
}

// LoginRateLimiter aplica uma janela fixa de tentativas de login por IP de
// origem. O estado é em memória e por instância: com várias réplicas, cada uma
// conta separadamente (use um backend compartilhado se precisar de limite
// global).
type LoginRateLimiter struct {
	mu       sync.Mutex
	attempts map[string]*attemptWindow
	limit    int
	window   time.Duration
}

func NewLoginRateLimiter(limit int, window time.Duration) *LoginRateLimiter {
	if limit <= 0 {
		limit = defaultLoginAttemptLimit
	}

	if window <= 0 {
		window = defaultLoginAttemptWindow
	}

	return &LoginRateLimiter{
		attempts: make(map[string]*attemptWindow),
		limit:    limit,
		window:   window,
	}
}

// Middleware responde 429 (página HTML) quando o IP estourou o limite da
// janela. O IP vem de ClientIP(), que respeita SetTrustedProxies.
func (l *LoginRateLimiter) Middleware(renderer *web.Renderer) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(c.ClientIP(), time.Now()) {
			c.Header("Retry-After", strconv.Itoa(int(l.window.Seconds())))
			renderer.RenderError(c.Writer, http.StatusTooManyRequests)
			c.Abort()

			return
		}

		c.Next()
	}
}

// MiddlewareJSON é a variante para os endpoints WebAuthn: mesma janela por IP,
// porém a chave é prefixada para separar o orçamento de cada fluxo e a resposta
// é JSON.
func (l *LoginRateLimiter) MiddlewareJSON(prefix string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(prefix+"|"+c.ClientIP(), time.Now()) {
			c.Header("Retry-After", strconv.Itoa(int(l.window.Seconds())))
			c.Header("Cache-Control", "no-store")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Muitas tentativas. Aguarde um instante.",
			})

			return
		}

		c.Next()
	}
}

func (l *LoginRateLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.attempts) >= maxLoginLimiterEntries {
		l.evict(now)
	}

	attempt, ok := l.attempts[ip]
	if !ok || now.After(attempt.reset) {
		l.attempts[ip] = &attemptWindow{count: 1, reset: now.Add(l.window)}

		return true
	}

	if attempt.count >= l.limit {
		return false
	}

	attempt.count++

	return true
}

// evict garante espaço no mapa: primeiro descarta janelas expiradas; se o teto
// continuar atingido (todos os IPs ativos), remove a entrada mais antiga. Sem
// esse segundo passo o mapa cresceria sem limite sob ataque distribuído.
func (l *LoginRateLimiter) evict(now time.Time) {
	for key, attempt := range l.attempts {
		if now.After(attempt.reset) {
			delete(l.attempts, key)
		}
	}

	if len(l.attempts) < maxLoginLimiterEntries {
		return
	}

	var (
		oldestKey string
		oldest    time.Time
		found     bool
	)

	for key, attempt := range l.attempts {
		if !found || attempt.reset.Before(oldest) {
			oldestKey, oldest, found = key, attempt.reset, true
		}
	}

	if found {
		delete(l.attempts, oldestKey)
	}
}
