// Package logging настраивает slog (JSON, NFR-M-3) и хранит логгер запроса в контексте.
package logging

import (
	"context"
	"io"
	"log/slog"
)

// New создаёт JSON-логгер.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}

type ctxKey struct{}

// WithLogger кладёт логгер в контекст (обычно уже с request_id).
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromContext возвращает логгер запроса или логгер по умолчанию.
func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}
