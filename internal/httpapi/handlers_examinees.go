package httpapi

import (
	"net/http"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type examineeHandlers struct {
	svc *service.Examinees
}

type examineeDTO struct {
	ID          int64      `json:"id"`
	ClientID    int64      `json:"client_id"`
	ClientName  string     `json:"client_name"`
	UserID      int64      `json:"user_id"`
	Login       string     `json:"login"`
	FullName    string     `json:"full_name"`
	Email       *string    `json:"email"`
	Position    *string    `json:"position"`
	Department  *string    `json:"department"`
	PersonnelNo *string    `json:"personnel_no"`
	IsActive    bool       `json:"is_active"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func toExaminee(x repo.Examinee) examineeDTO {
	d := examineeDTO{
		ID: x.ID, ClientID: x.ClientID, ClientName: x.ClientName, UserID: x.UserID, Login: x.Login, FullName: x.FullName, Email: x.Email,
		Position: x.Position, Department: x.Department, PersonnelNo: x.PersonnelNo, IsActive: x.IsActive,
		CreatedAt: x.CreatedAt.UTC(), UpdatedAt: x.UpdatedAt.UTC(),
	}
	if x.LastLoginAt != nil {
		t := x.LastLoginAt.UTC()
		d.LastLoginAt = &t
	}
	return d
}

type jobRecordDTO struct {
	ID         int64     `json:"id"`
	Position   *string   `json:"position"`
	Department *string   `json:"department"`
	ValidFrom  string    `json:"valid_from"`
	CreatedBy  *string   `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
}

type examineeCardDTO struct {
	Examinee examineeDTO    `json:"examinee"`
	History  []jobRecordDTO `json:"history"`
}

func toCard(x repo.Examinee, h []repo.JobRecord) examineeCardDTO {
	out := examineeCardDTO{Examinee: toExaminee(x), History: make([]jobRecordDTO, 0, len(h))}
	for _, j := range h {
		out.History = append(out.History, jobRecordDTO{
			ID: j.ID, Position: j.Position, Department: j.Department, ValidFrom: j.ValidFrom.Format(time.DateOnly),
			CreatedBy: j.CreatedBy, CreatedAt: j.CreatedAt.UTC(),
		})
	}
	return out
}

// list — GET /clients/{clientId}/examinees (FR-CL-4, NFR-P-5).
func (h *examineeHandlers) list(w http.ResponseWriter, r *http.Request) {
	clientID, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	h.writeList(w, r, clientID)
}

// listAll — GET /examinees: сотрудники всех клиентов в области видимости.
func (h *examineeHandlers) listAll(w http.ResponseWriter, r *http.Request) {
	h.writeList(w, r, 0)
}

func (h *examineeHandlers) writeList(w http.ResponseWriter, r *http.Request, clientID int64) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	sort, err := querySort(r, repo.ExamineeSorts, "full_name")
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
	f := repo.ExamineeFilter{ClientID: clientID, Query: q, IsActive: active, Sort: sort, Page: page}
	var (
		list  []repo.Examinee
		total int
	)
	if clientID == 0 {
		list, total, err = h.svc.ListAll(r.Context(), PrincipalFrom(r.Context()), f)
	} else {
		list, total, err = h.svc.List(r.Context(), PrincipalFrom(r.Context()), f)
	}
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]examineeDTO, 0, len(list))
	for _, x := range list {
		items = append(items, toExaminee(x))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// generate — POST /clients/{clientId}/examinees/generate (FR-CL-7).
func (h *examineeHandlers) generate(w http.ResponseWriter, r *http.Request) {
	clientID, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		People []struct {
			FullName       string  `json:"full_name"`
			PersonnelNo    *string `json:"personnel_no"`
			AllowNameMatch bool    `json:"allow_name_match"`
		} `json:"people"`
		Position   *string `json:"position"`
		Department *string `json:"department"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	people := make([]service.NewPerson, len(req.People))
	for i, p := range req.People {
		people[i] = service.NewPerson{FullName: p.FullName, PersonnelNo: p.PersonnelNo, AllowNameMatch: p.AllowNameMatch}
	}
	gen, err := h.svc.Generate(r.Context(), PrincipalFrom(r.Context()), clientID, service.GenerateInput{
		People: people, Position: req.Position, Department: req.Department,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	type item struct {
		Examinee examineeDTO `json:"examinee"`
		Password string      `json:"password"`
	}
	items := make([]item, 0, len(gen))
	for _, g := range gen {
		items = append(items, item{Examinee: toExaminee(g.Examinee), Password: g.Password})
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"items": items})
}

// get — GET /examinees/{examineeId}: сотрудник и история должностей (FR-CL-8).
func (h *examineeHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "examineeId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	x, hist, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toCard(x, hist))
}

// update — PUT /examinees/{examineeId}; is_active: false — блокировка (FR-AU-7).
func (h *examineeHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "examineeId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		FullName    string  `json:"full_name"`
		Email       *string `json:"email"`
		PersonnelNo *string `json:"personnel_no"`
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
	x, err := h.svc.Update(r.Context(), PrincipalFrom(r.Context()), id, service.ExamineeInput{
		FullName: req.FullName, Email: req.Email, PersonnelNo: req.PersonnelNo, IsActive: *req.IsActive,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toExaminee(x))
}

// addJob — POST /examinees/{examineeId}/job-history (FR-CL-8).
func (h *examineeHandlers) addJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "examineeId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Position   *string `json:"position"`
		Department *string `json:"department"`
		ValidFrom  *string `json:"valid_from"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	in := service.JobInput{Position: req.Position, Department: req.Department}
	if req.ValidFrom != nil {
		d, err := time.Parse(time.DateOnly, *req.ValidFrom)
		if err != nil {
			WriteError(w, r, apierr.FieldErrors(map[string]string{"valid_from": "invalid"}))
			return
		}
		in.ValidFrom = &d
	}
	x, hist, err := h.svc.AddJob(r.Context(), PrincipalFrom(r.Context()), id, in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toCard(x, hist))
}

// resetPassword — PUT /examinees/{examineeId}/password: новый пароль показывается один раз.
func (h *examineeHandlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "examineeId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	pw, err := h.svc.ResetPassword(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, passwordResetDTO{GeneratedPassword: pw})
}
