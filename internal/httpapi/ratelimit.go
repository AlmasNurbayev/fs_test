package httpapi

import (
	"net/netip"
	"sync"
	"time"
)

// rateLimiter — простое окно фиксированной длины на IP (NFR-S-6). Дополняет задержку
// по паре «логин + IP» (FR-AU-4): не даёт перебирать много логинов с одного адреса.
// Хранится в памяти процесса: экземпляр API один (7.4 требований).
type rateLimiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	start   time.Time
	counter map[netip.Addr]int
}

func newRateLimiter(limit int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, now: now, counter: map[netip.Addr]int{}}
}

// allow учитывает запрос и отвечает, укладывается ли он в лимит; второе значение —
// сколько секунд до нового окна.
func (l *rateLimiter) allow(ip netip.Addr) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.start) >= l.window {
		l.start = now
		clear(l.counter) // окно закончилось — счётчики и память освобождаются
	}
	l.counter[ip]++
	retry := int((l.window - now.Sub(l.start) + time.Second - 1) / time.Second)
	return l.counter[ip] <= l.limit, max(retry, 1)
}
