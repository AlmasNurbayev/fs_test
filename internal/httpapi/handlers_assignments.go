package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// Обработчики назначений (FR-AS-1…7).
type assignmentHandlers struct {
	svc *service.Assignments
}

type linkDTO struct {
	// URL пуст, только если токен ссылки не сохранён.
	URL *string `json:"url"`
}

type assignmentDTO struct {
	ID            int64      `json:"id"`
	TestID        int64      `json:"test_id"`
	TestName      *string    `json:"test_name"`
	TestNameKK    *string    `json:"test_name_kk"`
	ProjectID     int64      `json:"project_id"`
	ProjectName   string     `json:"project_name"`
	ClientID      int64      `json:"client_id"`
	ClientName    string     `json:"client_name"`
	ExamineeID    int64      `json:"examinee_id"`
	FullName      string     `json:"full_name"`
	Login         string     `json:"login"`
	AccessActive  bool       `json:"access_active"`
	Position      *string    `json:"position"`
	Department    *string    `json:"department"`
	StartsAt      *time.Time `json:"starts_at"`
	EndsAt        time.Time  `json:"ends_at"`
	TimeZone      string     `json:"time_zone"`
	AccessMethod  string     `json:"access_method"`
	MaxAttempts   int        `json:"max_attempts"`
	ExtraAttempts int        `json:"extra_attempts"`
	UsedAttempts  int        `json:"used_attempts"`
	TrainingGroup *string    `json:"training_group"`
	Comment       *string    `json:"comment"`
	Status        string     `json:"status"`
	Link          *linkDTO   `json:"link"` // действующая одноразовая ссылка
	CreatedAt     time.Time  `json:"created_at"`
	// QuestionsShort — начать нельзя: не хватает вопросов (FR-T-4); считается в списке.
	QuestionsShort bool `json:"questions_short"`
}

func (h *assignmentHandlers) dto(a repo.Assignment) assignmentDTO {
	d := assignmentDTO{
		ID: a.ID, TestID: a.TestID, TestName: a.TestName, TestNameKK: a.TestNameKK, ProjectID: a.ProjectID,
		ProjectName: a.ProjectName, ClientID: a.ClientID, ClientName: a.ClientName, ExamineeID: a.ExamineeID,
		FullName: a.FullName, Login: a.Login, AccessActive: a.AccessActive, Position: a.Position, Department: a.Department,
		EndsAt: a.EndsAt.UTC(), TimeZone: a.TimeZone, AccessMethod: a.AccessMethod, MaxAttempts: a.MaxAttempts,
		ExtraAttempts: a.ExtraAttempts, UsedAttempts: a.UsedAttempts, TrainingGroup: a.TrainingGroup, Comment: a.Comment,
		Status: a.Status, CreatedAt: a.CreatedAt.UTC(), QuestionsShort: a.QuestionsShort,
	}
	if a.StartsAt != nil {
		at := a.StartsAt.UTC()
		d.StartsAt = &at
	}
	if a.LinkID != nil && a.RevokedAt == nil {
		d.Link = &linkDTO{}
		if a.LinkToken != nil {
			u := h.svc.LinkURL(*a.LinkToken)
			d.Link.URL = &u
		}
	}
	return d
}

func (h *assignmentHandlers) dtos(list []repo.Assignment) []assignmentDTO {
	out := make([]assignmentDTO, len(list))
	for i, a := range list {
		out[i] = h.dto(a)
	}
	return out
}

// list — GET /assignments?test_id=&project_id=&client_id=&status=&training_group=&q= (NFR-P-5).
func (h *assignmentHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f := repo.AssignmentFilter{Page: page, TrainingGroup: r.URL.Query().Get("training_group")}
	if f.Sort, err = querySort(r, repo.AssignmentSorts, "full_name"); err != nil {
		WriteError(w, r, err)
		return
	}
	if f.Query, err = querySearch(r); err != nil {
		WriteError(w, r, err)
		return
	}
	for name, dst := range map[string]*int64{"test_id": &f.TestID, "project_id": &f.ProjectID, "client_id": &f.ClientID} {
		if v := r.URL.Query().Get(name); v != "" {
			if *dst, err = strconv.ParseInt(v, 10, 64); err != nil || *dst < 1 {
				WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name}))
				return
			}
		}
	}
	if f.Status = r.URL.Query().Get("status"); f.Status != "" && !slices.Contains(repo.AssignmentStatuses, f.Status) {
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "status"}))
		return
	}
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": h.dtos(list), "total": total})
}

type candidateDTO struct {
	ID          int64   `json:"id"`
	FullName    string  `json:"full_name"`
	Login       string  `json:"login"`
	PersonnelNo *string `json:"personnel_no"`
	Position    *string `json:"position"`
	Department  *string `json:"department"`
	Assigned    bool    `json:"assigned"`
}

type myAssignmentDTO struct {
	ID            int64       `json:"id"`
	Name          *string     `json:"name"`
	NameKK        *string     `json:"name_kk"`
	Description   *string     `json:"description"`
	DescriptionKK *string     `json:"description_kk"`
	Languages     []string    `json:"languages"`
	QuestionCount int         `json:"question_count"`
	TimeLimitSec  *int        `json:"time_limit_sec"`
	PassMode      string      `json:"pass_mode"`
	PassScore     float64     `json:"pass_score"`
	StartsAt      *time.Time  `json:"starts_at"`
	EndsAt        time.Time   `json:"ends_at"`
	TimeZone      string      `json:"time_zone"`
	AttemptsTotal int         `json:"attempts_total"`
	AttemptsUsed  int         `json:"attempts_used"`
	State         string      `json:"state"`
	AttemptID     *int64      `json:"attempt_id"` // последняя попытка: продолжить или посмотреть результат
	Result        *myBriefDTO `json:"result"`     // итог последней завершённой попытки (решение 120)
}

type myBriefDTO struct {
	Annulled bool     `json:"annulled"`
	Review   bool     `json:"review"`
	Score    *float64 `json:"score"`
	MaxScore *float64 `json:"max_score"`
	Percent  *float64 `json:"percent"`
	Passed   *bool    `json:"passed"`
}

func toMyAssignment(x service.MyItem) myAssignmentDTO {
	langs := []string{}
	if x.LangRU {
		langs = append(langs, "ru")
	}
	if x.LangKK {
		langs = append(langs, "kk")
	}
	var starts *time.Time
	if x.StartsAt != nil {
		t := x.StartsAt.UTC()
		starts = &t
	}
	var result *myBriefDTO
	if r := x.Result; r != nil {
		result = &myBriefDTO{Annulled: r.Annulled, Review: r.Review, Score: optHundredths(r.Score),
			MaxScore: optHundredths(r.MaxScore), Percent: optHundredths(r.Percent), Passed: r.Passed}
	}
	return myAssignmentDTO{
		ID: x.ID, Name: x.Name, NameKK: x.NameKK, Description: x.Description, DescriptionKK: x.DescriptionKK,
		Languages: langs, QuestionCount: x.QuestionCount, TimeLimitSec: x.TimeLimitSec,
		PassMode: x.PassMode, PassScore: x.PassScore, StartsAt: starts, EndsAt: x.EndsAt.UTC(), TimeZone: x.TimeZone,
		AttemptsTotal: x.AttemptsTotal, AttemptsUsed: x.AttemptsUsed, State: x.State, AttemptID: x.AttemptID,
		Result: result,
	}
}

// mine — GET /me/assignments: свои назначения тестируемого (FR-AT-1, FR-AT-2).
func (h *assignmentHandlers) mine(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Mine(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]myAssignmentDTO, len(list))
	for i, x := range list {
		items[i] = toMyAssignment(x)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// myProfile — GET /me/profile: ФИО, клиент, должность и подразделение тестируемого (FR-AT-1)
// и название организатора для приветствия (решение 131).
func (h *assignmentHandlers) myProfile(w http.ResponseWriter, r *http.Request) {
	x, err := h.svc.MyProfile(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var org *string
	if x.OrganizerName != "" {
		org = &x.OrganizerName
	}
	WriteJSON(w, http.StatusOK, myProfileDTO{
		FullName: x.FullName, ClientName: x.ClientName, Position: x.Position, Department: x.Department,
		OrganizerName: org,
	})
}

// myProfileDTO — схема MyProfile: только то, что тестируемый видит о себе.
type myProfileDTO struct {
	FullName   string  `json:"full_name"`
	ClientName string  `json:"client_name"`
	Position   *string `json:"position"`
	Department *string `json:"department"`
	// OrganizerName — название организатора из реквизитов; null, если не задано.
	OrganizerName *string `json:"organizer_name"`
}

// form — GET /tests/{testId}/assignment-form.
func (h *assignmentHandlers) form(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := h.svc.Form(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	people := make([]candidateDTO, len(f.Examinees))
	for i, x := range f.Examinees {
		people[i] = candidateDTO(x)
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"time_zone": f.TimeZone, "max_attempts": f.MaxAttempts,
		"training_groups": append([]string{}, f.TrainingGroups...), "examinees": people,
	})
}

type assignReq struct {
	TestID        int64   `json:"test_id"`
	ExamineeIDs   []int64 `json:"examinee_ids"`
	StartsAt      *string `json:"starts_at"`
	EndsAt        string  `json:"ends_at"`
	TimeZone      string  `json:"time_zone"`
	AccessMethod  string  `json:"access_method"`
	MaxAttempts   *int    `json:"max_attempts"`
	TrainingGroup *string `json:"training_group"`
	Comment       *string `json:"comment"`
	Publish       bool    `json:"publish"`
}

type skippedDTO struct {
	ExamineeID int64  `json:"examinee_id"`
	FullName   string `json:"full_name"`
	Reason     string `json:"reason"`
}

// create — POST /assignments.
func (h *assignmentHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req assignReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	created, skipped, err := h.svc.Create(r.Context(), PrincipalFrom(r.Context()), service.AssignmentInput(req))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	rest := make([]skippedDTO, len(skipped))
	for i, x := range skipped {
		rest[i] = skippedDTO(x)
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"created": h.dtos(created), "skipped": rest})
}

type assignmentIDsReq struct {
	AssignmentIDs []int64 `json:"assignment_ids"`
}

// bulk — отзыв и дополнительная попытка отмеченным назначениям.
func (h *assignmentHandlers) bulk(
	do func(context.Context, *auth.Principal, []int64) ([]repo.Assignment, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req assignmentIDsReq
		if err := decodeJSON(w, r, &req); err != nil {
			WriteError(w, r, err)
			return
		}
		list, err := do(r.Context(), PrincipalFrom(r.Context()), req.AssignmentIDs)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": h.dtos(list)})
	}
}

type extendReq struct {
	AssignmentIDs []int64 `json:"assignment_ids"`
	EndsAt        string  `json:"ends_at"`
	TimeZone      string  `json:"time_zone"`
}

// extend — POST /assignments/extend (FR-AS-7).
func (h *assignmentHandlers) extend(w http.ResponseWriter, r *http.Request) {
	var req extendReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	list, err := h.svc.Extend(r.Context(), PrincipalFrom(r.Context()), req.AssignmentIDs, req.EndsAt, req.TimeZone)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": h.dtos(list)})
}

// link — выдать новую ссылку или отозвать действующую (FR-AS-6).
func (h *assignmentHandlers) link(
	do func(context.Context, *auth.Principal, int64) (repo.Assignment, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "assignmentId")
		if err != nil {
			WriteError(w, r, err)
			return
		}
		a, err := do(r.Context(), PrincipalFrom(r.Context()), id)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		WriteJSON(w, http.StatusOK, h.dto(a))
	}
}
