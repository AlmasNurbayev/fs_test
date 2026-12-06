// Package httpapi — HTTP-слой (handler): маршруты, middleware, ответы в формате API.
package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
)

// WriteJSON пишет ответ в JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError пишет ошибку в формате { "code", "message", "details" }.
// Неизвестные ошибки логируются и отдаются как internal без подробностей.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e, ok := apierr.As(err)
	if !ok {
		e = apierr.FromDB(err)
	}
	if e == nil {
		logging.FromContext(r.Context()).Error("необработанная ошибка", "err", err)
		e = apierr.ErrInternal
	} else if e.Status >= http.StatusInternalServerError {
		logging.FromContext(r.Context()).Error("ошибка сервера", "err", err)
	}
	if e.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(e.RetryAfter))
	}
	WriteJSON(w, e.Status, e)
}
