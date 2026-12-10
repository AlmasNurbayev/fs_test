package httpapi

import (
	"net/http"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type clientHandlers struct {
	clients *service.Clients
}

type clientDTO struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	INN         *string   `json:"inn"`
	ContactName *string   `json:"contact_name"`
	Email       *string   `json:"email"`
	Phone       *string   `json:"phone"`
	Note        *string   `json:"note"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toClient(c repo.Client) clientDTO {
	return clientDTO{
		ID: c.ID, Code: c.Code, Name: c.Name, INN: c.INN, ContactName: c.ContactName,
		Email: c.Email, Phone: c.Phone, Note: c.Note, IsActive: c.IsActive,
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
	}
}

type clientListDTO struct {
	Items []clientDTO `json:"items"`
	Total int         `json:"total"`
}

type clientReq struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	INN         *string `json:"inn"`
	ContactName *string `json:"contact_name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
	Note        *string `json:"note"`
	IsActive    *bool   `json:"is_active"`
}

func (c clientReq) fields() repo.ClientFields {
	return repo.ClientFields{
		Code: c.Code, Name: c.Name, INN: c.INN, ContactName: c.ContactName,
		Email: c.Email, Phone: c.Phone, Note: c.Note,
	}
}

// list — GET /clients (FR-CL-2, NFR-P-5).
func (h *clientHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	sort, err := querySort(r, repo.ClientSorts, "name")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	active, err := queryBool(r, "is_active")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	q, err := querySearch(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	list, total, err := h.clients.List(r.Context(), PrincipalFrom(r.Context()), repo.ClientFilter{
		Query: q, IsActive: active, Sort: sort, Page: page,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	out := clientListDTO{Items: make([]clientDTO, 0, len(list)), Total: total}
	for _, c := range list {
		out.Items = append(out.Items, toClient(c))
	}
	WriteJSON(w, http.StatusOK, out)
}

// create — POST /clients (FR-CL-1).
func (h *clientHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req clientReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.clients.Create(r.Context(), PrincipalFrom(r.Context()), req.fields())
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toClient(c))
}

// get — GET /clients/{clientId}.
func (h *clientHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.clients.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toClient(c))
}

// update — PUT /clients/{clientId}; is_active: false — архивация (FR-CL-3).
func (h *clientHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req clientReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.IsActive == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"is_active": "required"}))
		return
	}
	c, err := h.clients.Update(r.Context(), PrincipalFrom(r.Context()), id,
		service.ClientInput{ClientFields: req.fields(), IsActive: *req.IsActive})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toClient(c))
}

// remove — DELETE /clients/{clientId}: только клиент без связанных данных (FR-CL-3).
func (h *clientHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.clients.Delete(r.Context(), PrincipalFrom(r.Context()), id); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type clientManagerDTO struct {
	ID         int64  `json:"id"`
	Login      string `json:"login"`
	FullName   string `json:"full_name"`
	IsActive   bool   `json:"is_active"`
	AllClients bool   `json:"all_clients"`
}

// managers — GET /clients/{clientId}/managers: кто из менеджеров видит клиента (решение 114).
func (h *clientHandlers) managers(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	list, err := h.clients.Managers(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]clientManagerDTO, len(list))
	for i, m := range list {
		items[i] = clientManagerDTO{ID: m.ID, Login: m.Login, FullName: m.FullName, IsActive: m.IsActive, AllClients: m.AllClients}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
