package httpapi

import (
	"net/http"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type softwareHandlers struct {
	svc *service.Software
}

type softwareDTO struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	ShortName     string    `json:"short_name"`
	IsActive      bool      `json:"is_active"`
	VersionsCount int       `json:"versions_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func toSoftware(s repo.Software) softwareDTO {
	return softwareDTO{
		ID: s.ID, Name: s.Name, ShortName: s.ShortName, IsActive: s.IsActive, VersionsCount: s.VersionsCount,
		CreatedAt: s.CreatedAt.UTC(), UpdatedAt: s.UpdatedAt.UTC(),
	}
}

type versionDTO struct {
	ID         int64     `json:"id"`
	SoftwareID int64     `json:"software_id"`
	Major      int       `json:"major"`
	Minor      int       `json:"minor"`
	Release    int       `json:"release"`
	Label      string    `json:"label"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
}

func toVersion(v repo.SoftwareVersion) versionDTO {
	return versionDTO{
		ID: v.ID, SoftwareID: v.SoftwareID, Major: v.Major, Minor: v.Minor, Release: v.Release,
		Label: service.VersionLabel(v.Major, v.Minor, v.Release), IsActive: v.IsActive, CreatedAt: v.CreatedAt.UTC(),
	}
}

type softwareReq struct {
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	IsActive  *bool  `json:"is_active"`
}

// list — GET /software (FR-PT-7, NFR-P-5).
func (h *softwareHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	sort, err := querySort(r, repo.SoftwareSorts, "name")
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
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), repo.SoftwareFilter{
		Query: q, IsActive: active, Sort: sort, Page: page,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]softwareDTO, 0, len(list))
	for _, s := range list {
		items = append(items, toSoftware(s))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// create — POST /software.
func (h *softwareHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	s, err := h.svc.Create(r.Context(), PrincipalFrom(r.Context()), repo.SoftwareFields{Name: req.Name, ShortName: req.ShortName})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toSoftware(s))
}

// get — GET /software/{softwareId}: ПО и его версии.
func (h *softwareHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "softwareId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	s, vs, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	versions := make([]versionDTO, 0, len(vs))
	for _, v := range vs {
		versions = append(versions, toVersion(v))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"software": toSoftware(s), "versions": versions})
}

// update — PUT /software/{softwareId}; is_active: false — архив.
func (h *softwareHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "softwareId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req softwareReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.IsActive == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"is_active": "required"}))
		return
	}
	s, err := h.svc.Update(r.Context(), PrincipalFrom(r.Context()), id, service.SoftwareInput{
		SoftwareFields: repo.SoftwareFields{Name: req.Name, ShortName: req.ShortName}, IsActive: *req.IsActive,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toSoftware(s))
}

// remove — DELETE /software/{softwareId}: только ПО без версий, вопросов и тестирований.
func (h *softwareHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "softwareId")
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

// createVersion — POST /software/{softwareId}/versions (решение 71).
func (h *softwareHandlers) createVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "softwareId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Major   *int `json:"major"`
		Minor   *int `json:"minor"`
		Release int  `json:"release"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	errs := map[string]string{}
	if req.Major == nil {
		errs["major"] = "required"
	}
	if req.Minor == nil {
		errs["minor"] = "required"
	}
	if len(errs) > 0 {
		WriteError(w, r, apierr.FieldErrors(errs))
		return
	}
	v, err := h.svc.CreateVersion(r.Context(), PrincipalFrom(r.Context()), id,
		service.VersionInput{Major: *req.Major, Minor: *req.Minor, Release: req.Release})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toVersion(v))
}

// updateVersion — PUT /software-versions/{versionId}: только признак активности.
func (h *softwareHandlers) updateVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "versionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		IsActive *bool `json:"is_active"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.IsActive == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"is_active": "required"}))
		return
	}
	v, err := h.svc.SetVersionActive(r.Context(), PrincipalFrom(r.Context()), id, *req.IsActive)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toVersion(v))
}

// removeVersion — DELETE /software-versions/{versionId}: только неиспользованная версия.
func (h *softwareHandlers) removeVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "versionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteVersion(r.Context(), PrincipalFrom(r.Context()), id); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
