package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
)

func TestRateLimiterWindow(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	l := newRateLimiter[string](3, time.Second, func() time.Time { return now })
	for i := 0; i < 3; i++ {
		if ok, _ := l.allow("a"); !ok {
			t.Fatalf("запрос %d в пределах лимита отклонён", i+1)
		}
	}
	ok, retry := l.allow("a")
	if ok || retry != 1 {
		t.Fatalf("четвёртый запрос: ok=%v retry=%d, ждём отказ и Retry-After 1", ok, retry)
	}
	if ok, _ := l.allow("b"); !ok {
		t.Fatal("счётчик одного ключа не должен задевать другой")
	}
	now = now.Add(time.Second)
	if ok, _ := l.allow("a"); !ok {
		t.Fatal("после окна счётчик должен сброситься")
	}
	if len(l.counter) != 1 {
		t.Fatalf("счётчики прошлого окна не освобождены: %d", len(l.counter))
	}
}

// Лимит — на пару «пользователь + попытка» (FR-AC-10): чужой номер попытки не даёт
// заблокировать её владельца.
func TestAttemptRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	l := newRateLimiter[attemptKey](2, time.Second, func() time.Time { return now })
	r := chi.NewRouter()
	r.With(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			uid, _ := strconv.ParseInt(req.Header.Get("X-User"), 10, 64)
			next.ServeHTTP(w, req.WithContext(withPrincipal(req.Context(), &auth.Principal{UserID: uid})))
		})
	}, AttemptRateLimit(l)).Get("/me/attempts/{attemptId}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	get := func(user, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-User", user)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	for i := 0; i < 2; i++ {
		if c := get("1", "/me/attempts/5").Code; c != http.StatusOK {
			t.Fatalf("запрос %d: %d", i+1, c)
		}
	}
	rec := get("1", "/me/attempts/5")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("сверх лимита: %d, Retry-After=%q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if body := decodeError(t, rec); body["code"] != "too_many_requests" {
		t.Fatalf("код ошибки: %v", body["code"])
	}
	if c := get("2", "/me/attempts/5").Code; c != http.StatusOK {
		t.Fatalf("другой пользователь той же попытки заблокирован: %d", c)
	}
	if c := get("1", "/me/attempts/6").Code; c != http.StatusOK {
		t.Fatalf("другая попытка того же пользователя заблокирована: %d", c)
	}
	if c := get("1", "/me/attempts/abc").Code; c != http.StatusOK {
		t.Fatalf("непонятный номер должен дойти до обработчика: %d", c)
	}
	now = now.Add(time.Second)
	if c := get("1", "/me/attempts/5").Code; c != http.StatusOK {
		t.Fatalf("после окна: %d", c)
	}
}

// NFR-S-6, решение 132: загрузка файлов ограничена на пользователя; тело сверх лимита
// не читается, другой пользователь не задет.
func TestUserRateLimit(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	l := newRateLimiter[int64](2, time.Minute, func() time.Time { return now })
	reads := 0
	h := UserRateLimit(l)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reads++
		w.WriteHeader(http.StatusCreated)
	}))
	post := func(user int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/images", nil)
		req = req.WithContext(withPrincipal(req.Context(), &auth.Principal{UserID: user}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for i := 0; i < 2; i++ {
		if c := post(1).Code; c != http.StatusCreated {
			t.Fatalf("загрузка %d: %d", i+1, c)
		}
	}
	rec := post(1)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" || reads != 2 {
		t.Fatalf("сверх лимита: %d, Retry-After=%q, обработчик вызван %d раз", rec.Code, rec.Header().Get("Retry-After"), reads)
	}
	if c := post(2).Code; c != http.StatusCreated {
		t.Fatalf("другой пользователь: %d", c)
	}
}
