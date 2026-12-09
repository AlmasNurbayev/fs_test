package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/eventlog"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newTestRouter(db Pinger) http.Handler {
	return NewRouter(Deps{Logger: discardLogger(), DB: db, Version: "test"})
}

func do(h http.Handler, method, path string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("тело не JSON: %v", err)
	}
	return body
}

func TestHealthz(t *testing.T) {
	rec := do(newTestRouter(fakeDB{}), http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	rec = do(newTestRouter(fakeDB{err: errors.New("down")}), http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	if body := decodeError(t, rec); body["code"] != "unavailable" {
		t.Errorf("code = %v", body["code"])
	}
}

func TestNotFoundIsAPIError(t *testing.T) {
	rec := do(newTestRouter(fakeDB{}), http.MethodGet, "/api/v1/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decodeError(t, rec)
	if body["code"] != "not_found" || body["message"] == "" {
		t.Errorf("тело = %v", body)
	}
}

func TestRequestID(t *testing.T) {
	h := newTestRouter(fakeDB{})

	rec := do(h, http.MethodGet, "/healthz", http.Header{RequestIDHeader: {"abcdef12-3456"}})
	if got := rec.Header().Get(RequestIDHeader); got != "abcdef12-3456" {
		t.Errorf("корректный id прокси должен сохраняться, получено %q", got)
	}

	rec = do(h, http.MethodGet, "/healthz", http.Header{RequestIDHeader: {"<script>"}})
	if got := rec.Header().Get(RequestIDHeader); got == "<script>" || len(got) != 32 {
		t.Errorf("некорректный id должен заменяться новым, получено %q", got)
	}
}

func TestRecoverer(t *testing.T) {
	h := RequestID(slog.New(slog.NewTextHandler(io.Discard, nil)))(Recoverer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { panic("boom") })))
	rec := do(h, http.MethodGet, "/", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if body := decodeError(t, rec); body["code"] != "internal" {
		t.Errorf("code = %v", body["code"])
	}
}

func TestReadyz(t *testing.T) {
	ready := func(ps []eventlog.Problem, err error) Deps {
		return Deps{Logger: discardLogger(), DB: fakeDB{}, Version: "test",
			Readiness: func(context.Context) ([]eventlog.Problem, error) { return ps, err }}
	}
	body := func(rec *httptest.ResponseRecorder) map[string]any {
		var m map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	rec := do(NewRouter(ready(nil, nil)), http.MethodGet, "/readyz", nil)
	if m := body(rec); rec.Code != http.StatusOK || m["status"] != "ok" || len(m["problems"].([]any)) != 0 {
		t.Fatalf("без замечаний: %d %v", rec.Code, m)
	}

	ps := []eventlog.Problem{{Code: eventlog.ProblemNoNext, Message: "нет секции"}}
	rec = do(NewRouter(ready(ps, nil)), http.MethodGet, "/readyz", nil)
	m := body(rec)
	if rec.Code != http.StatusOK || m["status"] != "degraded" || m["problems"].([]any)[0].(map[string]any)["code"] != eventlog.ProblemNoNext {
		t.Fatalf("нет секции: %d %v", rec.Code, m)
	}

	if rec := do(NewRouter(ready(nil, errors.New("down"))), http.MethodGet, "/readyz", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ошибка проверки: %d", rec.Code)
	}
	d := ready(nil, nil)
	d.DB = fakeDB{err: errors.New("down")}
	if rec := do(NewRouter(d), http.MethodGet, "/readyz", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("БД недоступна: %d", rec.Code)
	}
	// Без Readiness (например, в тестах) замечаний нет.
	if rec := do(newTestRouter(fakeDB{}), http.MethodGet, "/readyz", nil); rec.Code != http.StatusOK {
		t.Fatalf("без Readiness: %d", rec.Code)
	}
}
