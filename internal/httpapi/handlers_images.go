package httpapi

import (
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type imageHandlers struct {
	svc *service.Images
}

type imageDTO struct {
	ID            int64  `json:"id"`
	OwnerClientID *int64 `json:"owner_client_id"`
	Mime          string `json:"mime"`
	SizeBytes     int    `json:"size_bytes"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
}

func toImage(i repo.Image) imageDTO {
	return imageDTO{ID: i.ID, OwnerClientID: i.OwnerClientID, Mime: i.Mime, SizeBytes: i.SizeBytes, Width: i.Width, Height: i.Height}
}

// multipartOverhead — запас сверх файла на границы и заголовки multipart.
const multipartOverhead = 64 << 10

// readFile читает поле file из multipart-тела не длиннее limit+1 байта (лишний байт — признак
// превышения), не сбрасывая файл на диск. Другие поля не принимаются.
func readFile(w http.ResponseWriter, r *http.Request, limit int) ([]byte, error) {
	bad := func(reason string) error { return apierr.ErrBadRequest.WithDetails(map[string]any{"reason": reason}) }
	r.Body = http.MaxBytesReader(w, r.Body, int64(limit)+multipartOverhead)
	parts, err := r.MultipartReader()
	if err != nil {
		return nil, bad("invalid_multipart")
	}
	var data []byte
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil && (part.FormName() != "file" || data != nil) {
			return nil, bad("unexpected_field")
		}
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(part, int64(limit)+1))
		}
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxErr):
			return make([]byte, limit+1), nil // сервис ответит «слишком большой файл»
		case err != nil:
			return nil, bad("invalid_multipart")
		case len(data) > limit:
			return data, nil
		}
	}
	if data == nil {
		return nil, apierr.FieldErrors(map[string]string{"file": "required"})
	}
	return data, nil
}

// upload — POST /images?owner= (FR-IMG-3, FR-IMG-4): 201 — новая картинка, 200 — такой файл
// у владельца уже есть.
func (h *imageHandlers) upload(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	limits, err := h.svc.Limits(r.Context(), p)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	owner, err := parseOwner(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	data, err := readFile(w, r, limits.MaxBytes)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	img, created, err := h.svc.Upload(r.Context(), p, owner, data)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	WriteJSON(w, status, toImage(img))
}

// get — GET /images/{imageId}: содержимое с ETag. Браузер хранит копию, но каждый раз
// спрашивает сервер (no-cache), поэтому права проверяются при каждом показе (NFR-S-3).
func (h *imageHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "imageId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	p := PrincipalFrom(r.Context())
	img, err := h.svc.Get(r.Context(), p, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	etag := `"` + hex.EncodeToString(img.SHA256) + `"`
	header := w.Header()
	if strings.Contains(r.Header.Get("If-None-Match"), etag) {
		header.Set("ETag", etag)
		header.Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data, err := h.svc.Data(r.Context(), p, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	header.Set("ETag", etag)
	header.Set("Cache-Control", "private, no-cache")
	header.Set("Content-Type", img.Mime)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("Content-Disposition", "inline")
	// Не XSS: тип — только картиночный, определён по содержимому при загрузке (FR-IMG-4), ответ
	// с nosniff и CSP default-src 'none' браузер страницей не считает.
	_, _ = w.Write(data) //nolint:gosec // G705: байты картинки, см. выше
}
