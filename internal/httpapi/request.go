package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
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

// querySort — сортировка списка (NFR-P-5): `sort=поле` или `sort=-поле` (по убыванию).
// Поле — только из allowed; пустой параметр — def по возрастанию.
func querySort(r *http.Request, allowed map[string]string, def string) (repo.Sort, error) {
	s := r.URL.Query().Get("sort")
	if s == "" {
		return repo.Sort{Field: def}, nil
	}
	desc := strings.HasPrefix(s, "-")
	field := strings.TrimPrefix(s, "-")
	if _, ok := allowed[field]; !ok {
		return repo.Sort{}, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "sort"})
	}
	return repo.Sort{Field: field, Desc: desc}, nil
}

// queryPage — limit и offset списка (NFR-P-5).
func queryPage(r *http.Request) (repo.Page, error) {
	limit, err := queryInt(r, "limit", 50, 1, 200)
	if err != nil {
		return repo.Page{}, err
	}
	offset, err := queryInt(r, "offset", 0, 0, 1<<30)
	return repo.Page{Limit: limit, Offset: offset}, err
}

// querySearch — строка поиска не длиннее 200 символов.
func querySearch(r *http.Request) (string, error) {
	q := r.URL.Query().Get("q")
	if len([]rune(q)) > 200 {
		return "", apierr.ErrBadRequest.WithDetails(map[string]any{"param": "q"})
	}
	return q, nil
}

// queryTime — необязательная метка времени RFC 3339.
func queryTime(r *http.Request, name string) (*time.Time, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name})
	}
	return &t, nil
}
