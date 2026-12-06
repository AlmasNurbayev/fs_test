package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

// Pinger — проверка доступности БД для /healthz.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps — зависимости HTTP-слоя.
type Deps struct {
	Logger  *slog.Logger
	DB      Pinger
	Version string
}

// NewRouter собирает маршруты. Всё API — под префиксом /api/v1.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestID(d.Logger), AccessLog, Recoverer)

	r.Get("/healthz", healthz(d))

	r.Route("/api/v1", func(api chi.Router) {
		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, apierr.ErrNotFound)
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, apierr.ErrMethodNotAllowed)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, apierr.ErrNotFound)
	})
	return r
}

// healthz — для healthcheck в docker-compose: процесс жив и база отвечает.
func healthz(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			WriteError(w, r, apierr.ErrUnavailable.WithCause(err))
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": d.Version})
	}
}
