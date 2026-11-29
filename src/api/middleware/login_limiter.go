package middleware

import (
	"net"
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
	// teto, as janelas expiradas são descartadas antes de criar outra.
	maxLoginLimiterEntries = 10_000
)

type attemptWindow struct {
	count int
	reset time.Time
}

// LoginRateLimiter aplica uma janela fixa de tentativas de login por IP de
// origem. O estado é em memória e por instância: com várias réplicas, cada uma
// conta separadamente.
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

// Middleware responde 429 quando o IP estourou o limite da janela.
func (l *LoginRateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(remoteIP(c.Request), time.Now()) {
			c.Header("Retry-After", strconv.Itoa(int(l.window.Seconds())))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"message": "too many login attempts",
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
		for key, attempt := range l.attempts {
			if now.After(attempt.reset) {
				delete(l.attempts, key)
			}
		}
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

// remoteIP usa o endereço da conexão, não X-Forwarded-For: o Gin, sem
// SetTrustedProxies, confia em qualquer proxy e o header seria falseável.
// Atrás de um proxy confiável, configure os proxies e adapte esta função.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}
