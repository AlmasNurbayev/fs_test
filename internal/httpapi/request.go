package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

// maxJSONBody — предел тела JSON-запроса; файлы идут отдельными multipart-запросами.
const maxJSONBody = 1 << 20

// decodeJSON читает тело запроса в v: один JSON-объект, без неизвестных полей.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "body_too_large"})
		}
		return apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "invalid_json", "error": err.Error()}).WithCause(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return apierr.ErrBadRequest.WithDetails(map[string]any{"reason": "trailing_data"})
	}
	return nil
}

// pathID — положительный целый параметр пути.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id < 1 {
		return 0, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name})
	}
	return id, nil
}

// queryInt — целый параметр запроса в пределах [lo, hi]; пустой — def.
func queryInt(r *http.Request, name string, def, lo, hi int) (int, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name})
	}
	return n, nil
}

// queryBool — необязательный логический параметр.
func queryBool(r *http.Request, name string) (*bool, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return nil, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name})
	}
	return &b, nil
}
