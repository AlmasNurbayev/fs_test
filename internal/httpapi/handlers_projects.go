package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type projectHandlers struct {
	svc *service.Projects
}

type projectDTO struct {
	ID          int64     `json:"id"`
	ClientID    int64     `json:"client_id"`
	ClientName  string    `json:"client_name"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toProject(p repo.Project) projectDTO {
	return projectDTO{
		ID: p.ID, ClientID: p.ClientID, ClientName: p.ClientName, Code: p.Code, Name: p.Name,
		Description: p.Description, IsActive: p.IsActive, CreatedAt: p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(),
	}
}

type projectReq struct {
	ClientID    int64   `json:"client_id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

func (p projectReq) fields() repo.ProjectFields {
	return repo.ProjectFields{Code: p.Code, Name: p.Name, Description: p.Description}
}

// list — GET /projects?client_id= (FR-PT-1, NFR-P-5).
func (h *projectHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	sort, err := querySort(r, repo.ProjectSorts, "name")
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
	var clientID int64
	if s := r.URL.Query().Get("client_id"); s != "" {
		if clientID, err = strconv.ParseInt(s, 10, 64); err != nil || clientID < 1 {
			WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "client_id"}))
			return
		}
	}
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), repo.ProjectFilter{
		ClientID: clientID, Query: q, IsActive: active, Sort: sort, Page: page,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]projectDTO, 0, len(list))
	for _, p := range list {
		items = append(items, toProject(p))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// create — POST /projects (FR-PT-1).
func (h *projectHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req projectReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.ClientID < 1 {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"client_id": "required"}))
		return
	}
	p, err := h.svc.Create(r.Context(), PrincipalFrom(r.Context()), req.ClientID, req.fields())
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toProject(p))
}

// get — GET /projects/{projectId}.
func (h *projectHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	p, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toProject(p))
}

// update — PUT /projects/{projectId}; is_active: false — архивация. Клиент не меняется.
func (h *projectHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Code        string  `json:"code"`
		Name        string  `json:"name"`
		Description *string `json:"description"`
		IsActive    *bool   `json:"is_active"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.IsActive == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"is_active": "required"}))
		return
	}
	p, err := h.svc.Update(r.Context(), PrincipalFrom(r.Context()), id, service.ProjectInput{
		ProjectFields: repo.ProjectFields{Code: req.Code, Name: req.Name, Description: req.Description},
		IsActive:      *req.IsActive,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toProject(p))
}

// remove — DELETE /projects/{projectId}: только проект без тестов.
func (h *projectHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), PrincipalFrom(r.Context()), id); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
