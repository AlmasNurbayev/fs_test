package httpapi

import (
	"net/http"
	"strconv"

	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// settingsHandlers — настройки системы; в MVP только реквизиты и логотип организатора (FR-RE-7).
type settingsHandlers struct {
	organizer *service.Organizer
}

type organizerDTO struct {
	Name       string    `json:"name"`
	Requisites string    `json:"requisites"`
	Logo       *imageDTO `json:"logo"`
}

func toOrganizer(o service.OrganizerInfo) organizerDTO {
	out := organizerDTO{Name: o.Name, Requisites: o.Requisites}
	if o.Logo != nil {
		img := toImage(*o.Logo)
		out.Logo = &img
	}
	return out
}

// getOrganizer — GET /settings/organizer.
func (h *settingsHandlers) getOrganizer(w http.ResponseWriter, r *http.Request) {
	o, err := h.organizer.Get(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toOrganizer(o))
}

// updateOrganizer — PUT /settings/organizer: название и реквизиты.
func (h *settingsHandlers) updateOrganizer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string `json:"name"`
		Requisites string `json:"requisites"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		WriteError(w, r, err)
		return
	}
	o, err := h.organizer.Update(r.Context(), PrincipalFrom(r.Context()), in.Name, in.Requisites)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toOrganizer(o))
}

// putLogo — PUT /settings/organizer/logo: файл PNG или JPEG в поле file.
func (h *settingsHandlers) putLogo(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	limit, err := h.organizer.LogoLimit(r.Context(), p)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	data, err := readFile(w, r, limit)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	o, err := h.organizer.SetLogo(r.Context(), p, data)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toOrganizer(o))
}

// deleteLogo — DELETE /settings/organizer/logo.
func (h *settingsHandlers) deleteLogo(w http.ResponseWriter, r *http.Request) {
	o, err := h.organizer.DeleteLogo(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toOrganizer(o))
}

// getLogo — GET /settings/organizer/logo: содержимое для просмотра в настройках.
func (h *settingsHandlers) getLogo(w http.ResponseWriter, r *http.Request) {
	img, data, err := h.organizer.Logo(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	header := w.Header()
	header.Set("Cache-Control", "private, no-store")
	header.Set("Content-Type", img.Mime)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("Content-Disposition", "inline")
	// Не XSS: только PNG или JPEG, тип определён по содержимому при загрузке, ответ с nosniff.
	_, _ = w.Write(data) //nolint:gosec // G705: байты картинки, см. выше
}

// sample — GET /settings/organizer/sample: образец PDF с логотипом и реквизитами.
func (h *settingsHandlers) sample(w http.ResponseWriter, r *http.Request) {
	data, err := h.organizer.Sample(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writePDF(w, "sample.pdf", data)
}
