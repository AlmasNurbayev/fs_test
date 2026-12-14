package httpapi

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

// rateLimiter — простое окно фиксированной длины на ключ: IP для входа (NFR-S-6), пара
// «пользователь + попытка» для прохождения (FR-AC-10). Вход дополняет задержку по паре
// «логин + IP» (FR-AU-4): не даёт перебирать много логинов с одного адреса.
// Хранится в памяти процесса: экземпляр API один (7.4 требований).
type rateLimiter[K comparable] struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	start   time.Time
	counter map[K]int
}

func newRateLimiter[K comparable](limit int, window time.Duration, now func() time.Time) *rateLimiter[K] {
	return &rateLimiter[K]{limit: limit, window: window, now: now, counter: map[K]int{}}
}

// allow учитывает запрос и отвечает, укладывается ли он в лимит; второе значение —
// сколько секунд до нового окна.
func (l *rateLimiter[K]) allow(key K) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.start) >= l.window {
		l.start = now
		clear(l.counter) // окно закончилось — счётчики и память освобождаются
	}
	l.counter[key]++
	retry := int((l.window - now.Sub(l.start) + time.Second - 1) / time.Second)
	return l.counter[key] <= l.limit, max(retry, 1)
}

// attemptKey — чьи запросы и к какой попытке считаются вместе. Пользователь входит в ключ,
// чтобы чужой номер попытки нельзя было засыпать запросами и заблокировать владельцу ход.
type attemptKey struct{ user, attempt int64 }

// AttemptRateLimit ограничивает частоту запросов к одной попытке (FR-AC-10): сверх лимита —
// 429 с Retry-After, ничего не записывается. Стоит после входа, до сервиса. Номер, который
// не разобрать, пропускается: обработчик сам ответит 400.
func AttemptRateLimit(l *rateLimiter[attemptKey]) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := PrincipalFrom(r.Context())
			id, err := strconv.ParseInt(chi.URLParam(r, "attemptId"), 10, 64)
			if p == nil || err != nil {
				next.ServeHTTP(w, r)
				return
			}
			if ok, retry := l.allow(attemptKey{user: p.UserID, attempt: id}); !ok {
				WriteError(w, r, apierr.ErrTooManyRequests.WithRetryAfter(retry))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// UserRateLimit ограничивает частоту запросов одного пользователя (NFR-S-6): загрузка файлов
// читает и разбирает до сотен мегабайт, и цикл на скриптах не должен занять ими сервер.
// Стоит после входа и до чтения тела: сверх лимита — 429 с Retry-After, тело не читается.
func UserRateLimit(l *rateLimiter[int64]) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p := PrincipalFrom(r.Context()); p != nil {
				if ok, retry := l.allow(p.UserID); !ok {
					WriteError(w, r, apierr.ErrTooManyRequests.WithRetryAfter(retry))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
