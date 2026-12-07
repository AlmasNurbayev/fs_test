package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type topicHandlers struct {
	svc *service.Topics
}

type topicDTO struct {
	ID              int64     `json:"id"`
	ParentID        *int64    `json:"parent_id"`
	OwnerClientID   *int64    `json:"owner_client_id"`
	OwnerName       *string   `json:"owner_name"`
	Name            string    `json:"name"`
	NameKK          *string   `json:"name_kk"`
	Description     *string   `json:"description"`
	IsActive        bool      `json:"is_active"`
	QuestionsTotal  int       `json:"questions_total"`
	QuestionsActive int       `json:"questions_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func toTopic(t repo.Topic) topicDTO {
	return topicDTO{
		ID: t.ID, ParentID: t.ParentID, OwnerClientID: t.OwnerClientID, OwnerName: t.OwnerName,
		Name: t.Name, NameKK: t.NameKK, Description: t.Description, IsActive: t.IsActive,
		QuestionsTotal: t.QuestionsTotal, QuestionsActive: t.QuestionsActive,
		CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC(),
	}
}

type topicRefDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

type topicVersionDTO struct {
	SoftwareID        int64  `json:"software_id"`
	SoftwareShortName string `json:"software_short_name"`
	VersionID         int64  `json:"version_id"`
	Label             string `json:"label"`
	QuestionsTotal    int    `json:"questions_total"`
	QuestionsActive   int    `json:"questions_active"`
}

type countsDTO struct {
	QuestionsTotal  int `json:"questions_total"`
	QuestionsActive int `json:"questions_active"`
}

// parseOwner — параметр owner: `org` (библиотека организатора) или `client:{id}`.
func parseOwner(r *http.Request) (*int64, error) {
	v := r.URL.Query().Get("owner")
	if v == "org" {
		return nil, nil
	}
	if s, ok := strings.CutPrefix(v, "client:"); ok {
		if id, err := strconv.ParseInt(s, 10, 64); err == nil && id > 0 {
			return &id, nil
		}
	}
	return nil, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "owner"})
}

// list — GET /topics?owner= (FR-PT-2): дерево тем владельца плоским списком.
func (h *topicHandlers) list(w http.ResponseWriter, r *http.Request) {
	owner, err := parseOwner(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var softwareID *int64
	if s := r.URL.Query().Get("software_id"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id < 1 {
			WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "software_id"}))
			return
		}
		softwareID = &id
	}
	list, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), owner, softwareID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]topicDTO, 0, len(list))
	for _, t := range list {
		items = append(items, toTopic(t))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// create — POST /topics (FR-PT-1a).
func (h *topicHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OwnerClientID *int64  `json:"owner_client_id"`
		ParentID      *int64  `json:"parent_id"`
		Name          string  `json:"name"`
		NameKK        *string `json:"name_kk"`
		Description   *string `json:"description"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	t, err := h.svc.Create(r.Context(), PrincipalFrom(r.Context()), req.OwnerClientID,
		repo.TopicFields{ParentID: req.ParentID, Name: req.Name, NameKK: req.NameKK, Description: req.Description})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toTopic(t))
}

// get — GET /topics/{topicId}: тема, путь от корня и вопросы по версиям ПО (FR-PT-3).
func (h *topicHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "topicId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	path := make([]topicRefDTO, 0, len(c.Path))
	for _, t := range c.Path {
		path = append(path, topicRefDTO{ID: t.ID, Name: t.Name, IsActive: t.IsActive})
	}
	versions := make([]topicVersionDTO, 0, len(c.Versions))
	for _, v := range c.Versions {
		versions = append(versions, topicVersionDTO{
			SoftwareID: v.SoftwareID, SoftwareShortName: v.SoftwareShortName, VersionID: v.VersionID,
			Label: service.VersionLabel(v.Major, v.Minor, v.Release), QuestionsTotal: v.Total, QuestionsActive: v.Active,
		})
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"topic": toTopic(c.Topic), "path": path, "archived_by_parent": c.ArchivedByParent,
		"versions": versions, "no_software": countsDTO{QuestionsTotal: c.NoSoftwareTotal, QuestionsActive: c.NoSoftwareActive},
	})
}

// update — PUT /topics/{topicId}: правка, перенос и архивация (решение 72).
func (h *topicHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "topicId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		ParentID    *int64  `json:"parent_id"`
		Name        string  `json:"name"`
		NameKK      *string `json:"name_kk"`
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
	t, err := h.svc.Update(r.Context(), PrincipalFrom(r.Context()), id, service.TopicInput{
		TopicFields: repo.TopicFields{ParentID: req.ParentID, Name: req.Name, NameKK: req.NameKK, Description: req.Description},
		IsActive:    *req.IsActive,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toTopic(t))
}

// remove — DELETE /topics/{topicId}: только тема без подтем, вопросов и ссылок (FR-PT-4).
func (h *topicHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "topicId")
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
