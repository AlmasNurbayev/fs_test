package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// reportHandlers — результаты для сотрудников: список попыток, детализация и журнал
// событий (FR-R-1, FR-RP-3, FR-AC-9).
type reportHandlers struct {
	svc *service.Reports
}

type annulmentDTO struct {
	At     time.Time `json:"at"`
	By     *string   `json:"by"`
	Reason string    `json:"reason"`
}

type attemptRowDTO struct {
	ID            int64         `json:"id"`
	AssignmentID  int64         `json:"assignment_id"`
	Number        int           `json:"number"`
	Status        string        `json:"status"`
	Lang          string        `json:"lang"`
	StartedAt     time.Time     `json:"started_at"`
	DeadlineAt    time.Time     `json:"deadline_at"`
	FinishedAt    *time.Time    `json:"finished_at"`
	FinishReason  *string       `json:"finish_reason"`
	SpentSec      *int          `json:"spent_sec"`
	Score         *float64      `json:"score"`
	MaxScore      *float64      `json:"max_score"`
	Percent       *float64      `json:"percent"`
	Passed        *bool         `json:"passed"`
	Annulment     *annulmentDTO `json:"annulment"`
	ExamineeID    int64         `json:"examinee_id"`
	FullName      string        `json:"full_name"`
	Login         string        `json:"login"`
	Position      *string       `json:"position"`
	Department    *string       `json:"department"`
	ClientID      int64         `json:"client_id"`
	ClientName    string        `json:"client_name"`
	ProjectID     int64         `json:"project_id"`
	ProjectName   string        `json:"project_name"`
	TestID        int64         `json:"test_id"`
	TestName      *string       `json:"test_name"`
	TestNameKK    *string       `json:"test_name_kk"`
	PassMode      string        `json:"pass_mode"`
	PassScore     float64       `json:"pass_score"`
	TrainingGroup *string       `json:"training_group"`
}

func optHundredths(v *int64) *float64 {
	if v == nil {
		return nil
	}
	return hundredths(*v)
}

func toAttemptRow(a repo.AttemptRow) attemptRowDTO {
	d := attemptRowDTO{
		ID: a.ID, AssignmentID: a.AssignmentID, Number: a.Number, Status: a.Status, Lang: a.Lang,
		StartedAt: a.StartedAt.UTC(), DeadlineAt: a.DeadlineAt.UTC(), FinishReason: a.FinishReason,
		Score: optHundredths(a.Score), MaxScore: optHundredths(a.MaxScore), Percent: optHundredths(a.Percent),
		Passed: a.Passed, ExamineeID: a.ExamineeID, FullName: a.FullName, Login: a.Login, Position: a.Position,
		Department: a.Department, ClientID: a.ClientID, ClientName: a.ClientName, ProjectID: a.ProjectID,
		ProjectName: a.ProjectName, TestID: a.TestID, TestName: a.TestName, TestNameKK: a.TestNameKK,
		PassMode: a.PassMode, PassScore: *hundredths(a.PassScore), TrainingGroup: a.TrainingGroup,
	}
	if a.FinishedAt != nil {
		at := a.FinishedAt.UTC()
		spent := int(at.Sub(a.StartedAt) / time.Second)
		d.FinishedAt, d.SpentSec = &at, &spent
	}
	if a.AnnulledAt != nil {
		d.Annulment = &annulmentDTO{At: a.AnnulledAt.UTC(), By: a.AnnulledByName}
		if a.AnnulReason != nil {
			d.Annulment.Reason = *a.AnnulReason
		}
	}
	return d
}

// list — GET /attempts (FR-R-1). По умолчанию — сначала последние начатые.
func (h *reportHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	query := r.URL.Query()
	f := repo.AttemptFilter{Page: page, TrainingGroup: query.Get("training_group"), Status: query.Get("status")}
	if query.Get("sort") == "" {
		f.Sort = repo.Sort{Field: "started_at", Desc: true}
	} else if f.Sort, err = querySort(r, repo.AttemptSorts, "started_at"); err != nil {
		WriteError(w, r, err)
		return
	}
	if f.Query, err = querySearch(r); err != nil {
		WriteError(w, r, err)
		return
	}
	for name, dst := range map[string]*int64{"client_id": &f.ClientID, "project_id": &f.ProjectID, "test_id": &f.TestID,
		"assignment_id": &f.AssignmentID, "examinee_id": &f.ExamineeID} {
		if v := query.Get(name); v != "" {
			if *dst, err = strconv.ParseInt(v, 10, 64); err != nil || *dst < 1 {
				WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name}))
				return
			}
		}
	}
	if f.Status != "" && !slices.Contains(repo.AttemptStatuses, f.Status) {
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "status"}))
		return
	}
	for name, dst := range map[string]**bool{"passed": &f.Passed, "annulled": &f.Annulled} {
		if *dst, err = queryBool(r, name); err != nil {
			WriteError(w, r, err)
			return
		}
	}
	for name, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if *dst, err = queryTime(r, name); err != nil {
			WriteError(w, r, err)
			return
		}
	}
	list, total, err := h.svc.Attempts(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]attemptRowDTO, len(list))
	for i, a := range list {
		items[i] = toAttemptRow(a)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

type reviewOptionDTO struct {
	Key      string  `json:"key"`
	Text     *string `json:"text"`
	TextKK   *string `json:"text_kk"`
	Selected bool    `json:"selected"`
	Correct  *bool   `json:"correct"`
}

type reviewQuestionDTO struct {
	Position      int               `json:"position"`
	QuestionID    int64             `json:"question_id"`
	Status        string            `json:"status"`
	Flagged       bool              `json:"flagged"`
	IssuedAt      *time.Time        `json:"issued_at"`
	AnsweredAt    *time.Time        `json:"answered_at"`
	Score         *float64          `json:"score"`
	Weight        float64           `json:"weight"`
	Type          string            `json:"type"`
	Text          *string           `json:"text"`
	TextKK        *string           `json:"text_kk"`
	Explanation   *string           `json:"explanation"`
	ExplanationKK *string           `json:"explanation_kk"`
	ImageIDs      []int64           `json:"image_ids"`
	Options       []reviewOptionDTO `json:"options"`
}

type attemptReviewDTO struct {
	attemptRowDTO
	ShowCorrect bool                `json:"show_correct"`
	Questions   []reviewQuestionDTO `json:"questions"`
}

// get — GET /attempts/{attemptId} (FR-RP-3, FR-LANG-7).
func (h *reportHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "attemptId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	v, err := h.svc.Attempt(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	d := attemptReviewDTO{attemptRowDTO: toAttemptRow(v.AttemptRow), ShowCorrect: v.ShowCorrect,
		Questions: make([]reviewQuestionDTO, len(v.Questions))}
	for i, q := range v.Questions {
		x := reviewQuestionDTO{
			Position: q.Position, QuestionID: q.QuestionID, Status: q.Status, Flagged: q.Flagged,
			IssuedAt: utcPtr(q.IssuedAt), AnsweredAt: utcPtr(q.AnsweredAt), Score: optHundredths(q.Score),
			Weight: *hundredths(q.Weight), Type: q.Type, Text: q.Text, TextKK: q.TextKK,
			Explanation: q.Explanation, ExplanationKK: q.ExplanationKK, ImageIDs: q.ImageIDs,
			Options: make([]reviewOptionDTO, len(q.Options)),
		}
		if x.ImageIDs == nil {
			x.ImageIDs = []int64{}
		}
		for j, o := range q.Options {
			x.Options[j] = reviewOptionDTO{Key: o.Key, Text: o.Text, TextKK: o.TextKK, Selected: o.Selected}
			if v.ShowCorrect {
				correct := o.Correct
				x.Options[j].Correct = &correct
			}
		}
		d.Questions[i] = x
	}
	WriteJSON(w, http.StatusOK, d)
}

type attemptEventDTO struct {
	ID        int64          `json:"id"`
	Type      string         `json:"type"`
	Position  *int           `json:"position"`
	Payload   map[string]any `json:"payload"`
	Seq       *int           `json:"seq"`
	At        time.Time      `json:"at"`
	IP        *string        `json:"ip"`
	UserAgent *string        `json:"user_agent"`
	SessionID *int64         `json:"session_id"`
}

// events — GET /attempts/{attemptId}/events (FR-AC-9).
func (h *reportHandlers) events(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "attemptId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	list, err := h.svc.AttemptEvents(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]attemptEventDTO, len(list))
	for i, e := range list {
		items[i] = attemptEventDTO{ID: e.ID, Type: e.Type, Position: e.Position, Payload: e.Payload, Seq: e.Seq,
			At: e.At.UTC(), IP: e.IP, UserAgent: e.UserAgent, SessionID: e.SessionID}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
