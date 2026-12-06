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
