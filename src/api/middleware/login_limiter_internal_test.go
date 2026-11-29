package middleware

import (
	"fmt"
	"testing"
	"time"
)

// O mapa em memória precisa ter teto: sob ataque distribuído com IPs sempre
// novos, sem a evicção o processo cresceria sem limite.
func TestLoginRateLimiter_MapNeverExceedsCap(t *testing.T) {
	limiter := NewLoginRateLimiter(10, time.Minute)
	now := time.Now()

	for i := 0; i < maxLoginLimiterEntries+100; i++ {
		ip := fmt.Sprintf("10.0.%d.%d", (i>>8)&0xff, i&0xff)
		limiter.allow(ip, now)
	}

	if len(limiter.attempts) > maxLoginLimiterEntries {
		t.Fatalf("mapa excedeu o teto: %d > %d", len(limiter.attempts), maxLoginLimiterEntries)
	}

	if len(limiter.attempts) != maxLoginLimiterEntries {
		t.Fatalf("mapa deveria estar no teto, está em %d", len(limiter.attempts))
	}
}

// Janelas expiradas são descartadas antes de qualquer remoção de entradas
// ainda ativas.
func TestLoginRateLimiter_EvictsExpiredWindows(t *testing.T) {
	limiter := NewLoginRateLimiter(10, time.Minute)
	now := time.Now()

	for i := 0; i < maxLoginLimiterEntries; i++ {
		ip := fmt.Sprintf("10.0.%d.%d", (i>>8)&0xff, i&0xff)
		limiter.allow(ip, now)
	}

	// Uma janela depois, todas as entradas antigas expiraram.
	limiter.allow("203.0.113.1", now.Add(2*time.Minute))

	if len(limiter.attempts) != 1 {
		t.Fatalf("esperava apenas a entrada nova, há %d", len(limiter.attempts))
	}
}
