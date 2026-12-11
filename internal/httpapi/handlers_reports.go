package httpapi

import (
	"math"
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
	Annulments  []annulmentEventDTO `json:"annulments"`
	Certificate *certificateDTO     `json:"certificate"`
}

// annulmentEventDTO — запись истории аннулирования (FR-AN-2).
type annulmentEventDTO struct {
	Action string    `json:"action"`
	Reason string    `json:"reason"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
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
		Questions: make([]reviewQuestionDTO, len(v.Questions)), Annulments: make([]annulmentEventDTO, len(v.Annulments)),
		Certificate: toCertificate(v.Certificate)}
	for i, x := range v.Annulments {
		d.Annulments[i] = annulmentEventDTO{Action: x.Action, Reason: x.Reason, By: x.UserName, At: x.At.UTC()}
	}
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

// reportFilter — общие параметры отчётов: период по дате назначения (решение 116),
// учебная группа и подразделение.
func reportFilter(r *http.Request) (repo.ReportFilter, error) {
	query := r.URL.Query()
	f := repo.ReportFilter{TrainingGroup: query.Get("training_group"), Department: query.Get("department")}
	var err error
	for name, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if *dst, err = queryTime(r, name); err != nil {
			return f, err
		}
	}
	for name, dst := range map[string]*int64{"project_id": &f.ProjectID, "test_id": &f.TestID} {
		if v := query.Get(name); v != "" {
			if *dst, err = strconv.ParseInt(v, 10, 64); err != nil || *dst < 1 {
				return f, apierr.ErrBadRequest.WithDetails(map[string]any{"param": name})
			}
		}
	}
	return f, nil
}

type briefDTO struct {
	AttemptID  int64     `json:"attempt_id"`
	Score      float64   `json:"score"`
	MaxScore   float64   `json:"max_score"`
	Percent    float64   `json:"percent"`
	Passed     bool      `json:"passed"`
	FinishedAt time.Time `json:"finished_at"`
}

func toBrief(b *repo.AttemptBrief) *briefDTO {
	if b == nil {
		return nil
	}
	return &briefDTO{AttemptID: b.ID, Score: *hundredths(b.Score), MaxScore: *hundredths(b.MaxScore),
		Percent: *hundredths(b.Percent), Passed: b.Passed, FinishedAt: b.FinishedAt.UTC()}
}

// reportAssignmentDTO — назначение в отчёте: без ссылок и токенов.
type reportAssignmentDTO struct {
	ID            int64     `json:"id"`
	TestID        int64     `json:"test_id"`
	TestName      *string   `json:"test_name"`
	TestNameKK    *string   `json:"test_name_kk"`
	ProjectID     int64     `json:"project_id"`
	ProjectName   string    `json:"project_name"`
	ExamineeID    int64     `json:"examinee_id"`
	FullName      string    `json:"full_name"`
	Login         string    `json:"login"`
	Position      *string   `json:"position"`
	Department    *string   `json:"department"`
	TrainingGroup *string   `json:"training_group"`
	Status        string    `json:"status"`
	AttemptsUsed  int       `json:"attempts_used"`
	AttemptsTotal int       `json:"attempts_total"`
	CreatedAt     time.Time `json:"created_at"`
	EndsAt        time.Time `json:"ends_at"`
	TimeZone      string    `json:"time_zone"`
}

func toReportAssignment(a repo.Assignment) reportAssignmentDTO {
	return reportAssignmentDTO{
		ID: a.ID, TestID: a.TestID, TestName: a.TestName, TestNameKK: a.TestNameKK, ProjectID: a.ProjectID,
		ProjectName: a.ProjectName, ExamineeID: a.ExamineeID, FullName: a.FullName, Login: a.Login,
		Position: a.Position, Department: a.Department, TrainingGroup: a.TrainingGroup, Status: a.Status,
		AttemptsUsed: a.UsedAttempts, AttemptsTotal: a.MaxAttempts + a.ExtraAttempts, CreatedAt: a.CreatedAt.UTC(),
		EndsAt: a.EndsAt.UTC(), TimeZone: a.TimeZone,
	}
}

type personalItemDTO struct {
	reportAssignmentDTO
	Attempts []attemptRowDTO `json:"attempts"`
}

// personal — GET /reports/examinees/{examineeId} (FR-RP-1).
func (h *reportHandlers) personal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "examineeId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	x, list, err := h.svc.PersonalReport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]personalItemDTO, len(list))
	for i, it := range list {
		items[i] = personalItemDTO{reportAssignmentDTO: toReportAssignment(it.Assignment), Attempts: make([]attemptRowDTO, len(it.Attempts))}
		for j, a := range it.Attempts {
			items[i].Attempts[j] = toAttemptRow(a)
		}
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"examinee": map[string]any{
			"id": x.ID, "full_name": x.FullName, "login": x.Login, "client_id": x.ClientID, "client_name": x.ClientName,
			"position": x.Position, "department": x.Department, "personnel_no": x.PersonnelNo,
		},
		"items": items,
	})
}

type testStatsDTO struct {
	TestID       *int64   `json:"test_id"`
	TestName     *string  `json:"test_name"`
	TestNameKK   *string  `json:"test_name_kk"`
	ProjectID    *int64   `json:"project_id"`
	ProjectName  *string  `json:"project_name"`
	Assigned     int      `json:"assigned"`
	Started      int      `json:"started"`
	Finished     int      `json:"finished"`
	Passed       int      `json:"passed"`
	Annulled     int      `json:"annulled"`
	Attempts     int      `json:"attempts"`
	Mean         *float64 `json:"mean_percent"`
	Median       *float64 `json:"median_percent"`
	Distribution [10]int  `json:"distribution"`
}

func toTestStats(s service.TestStats) testStatsDTO {
	d := testStatsDTO{Assigned: s.Assigned, Started: s.Started, Finished: s.Finished, Passed: s.Passed,
		Annulled: s.Annulled, Attempts: s.Attempts, Mean: optHundredths(s.Mean), Median: optHundredths(s.Median),
		Distribution: s.Distribution}
	if s.TestID != 0 {
		d.TestID, d.TestName, d.TestNameKK, d.ProjectID, d.ProjectName = &s.TestID, s.TestName, s.TestNameKK, &s.ProjectID, &s.ProjectName
	}
	return d
}

func statsBody(tests []service.TestStats, total service.TestStats) map[string]any {
	items := make([]testStatsDTO, len(tests))
	for i, s := range tests {
		items[i] = toTestStats(s)
	}
	return map[string]any{"tests": items, "total": toTestStats(total)}
}

// project — GET /reports/projects/{projectId} (FR-RJ-1).
func (h *reportHandlers) project(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	pr, tests, total, err := h.svc.ProjectSummary(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	body := statsBody(tests, total)
	body["project"] = map[string]any{"id": pr.ID, "name": pr.Name, "client_id": pr.ClientID, "client_name": pr.ClientName}
	WriteJSON(w, http.StatusOK, body)
}

type reportRowDTO struct {
	reportAssignmentDTO
	Last     *briefDTO `json:"last"`
	Best     *briefDTO `json:"best"`
	Annulled int       `json:"annulled_attempts"`
	// Действующий сертификат назначения (FR-RE-6).
	Certificate *certificateRefDTO `json:"certificate"`
}

// projectRows — GET /reports/projects/{projectId}/rows (FR-RJ-2).
func (h *reportHandlers) projectRows(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if f.Page, err = queryPage(r); err != nil {
		WriteError(w, r, err)
		return
	}
	if err := rowsFilter(r, &f); err != nil {
		WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.ProjectRows(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]reportRowDTO, len(list))
	for i, x := range list {
		items[i] = reportRowDTO{reportAssignmentDTO: toReportAssignment(x.Assignment), Last: toBrief(x.Last), Best: toBrief(x.Best), Annulled: x.Annulled,
			Certificate: toCertificateRef(x.CertificateID, x.CertificateNumber)}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// client — GET /reports/clients/{clientId} (FR-CL-6).
func (h *reportHandlers) client(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "clientId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	tests, total, err := h.svc.ClientSummary(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, statsBody(tests, total))
}

type myResultDTO struct {
	AttemptID    int64      `json:"attempt_id"`
	AssignmentID int64      `json:"assignment_id"`
	Name         *string    `json:"name"`
	NameKK       *string    `json:"name_kk"`
	Number       int        `json:"number"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Visibility   string     `json:"visibility"`
	Annulled     bool       `json:"annulled"`
	Score        *float64   `json:"score"`
	MaxScore     *float64   `json:"max_score"`
	Percent      *float64   `json:"percent"`
	Passed       *bool      `json:"passed"`
	// Действующий сертификат, если результат показывается (решение 130).
	Certificate *certificateRefDTO `json:"certificate"`
}

// mine — GET /me/results (FR-RP-4).
func (h *reportHandlers) mine(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.MyResults(r.Context(), PrincipalFrom(r.Context()), clientMeta(r))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]myResultDTO, len(list))
	for i, x := range list {
		items[i] = myResultDTO{AttemptID: x.AttemptID, AssignmentID: x.AssignmentID, Name: x.Name, NameKK: x.NameKK,
			Number: x.Number, Status: x.Status, StartedAt: x.StartedAt.UTC(), FinishedAt: utcPtr(x.FinishedAt),
			Visibility: x.Visibility, Annulled: x.Annulled, Score: optHundredths(x.Score), MaxScore: optHundredths(x.MaxScore),
			Percent: optHundredths(x.Percent), Passed: x.Passed,
			Certificate: toCertificateRef(x.CertificateID, x.CertificateNumber)}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// test — GET /reports/tests/{testId} (FR-RJ-7, решение 117).
func (h *reportHandlers) test(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	x, stats, groups, err := h.svc.TestSummary(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"test": map[string]any{
			"id": x.ID, "name": x.Name, "name_kk": x.NameKK, "project_id": x.ProjectID, "project_name": x.ProjectName,
			"client_id": x.ClientID, "client_name": x.ClientName, "status": x.Status, "pass_mode": x.PassMode,
			"pass_score": x.PassScore, "question_count": x.QuestionCount,
		},
		"stats":           toTestStats(stats),
		"training_groups": append([]string{}, groups...),
	})
}

type optionStatDTO struct {
	ID      int64   `json:"id"`
	Text    *string `json:"text"`
	TextKK  *string `json:"text_kk"`
	Correct bool    `json:"correct"`
	Chosen  int     `json:"chosen"`
}

type questionStatDTO struct {
	QuestionID int64           `json:"question_id"`
	Type       string          `json:"type"`
	Text       *string         `json:"text"`
	TextKK     *string         `json:"text_kk"`
	Weight     float64         `json:"weight"`
	Issued     int             `json:"issued"`
	Answered   int             `json:"answered"`
	Correct    int             `json:"correct"`
	Partial    int             `json:"partial"`
	Percent    *float64        `json:"score_percent"` // доля набранных баллов от возможных
	Options    []optionStatDTO `json:"options"`
}

// questions — GET /reports/tests/{testId}/questions (FR-RJ-5).
func (h *reportHandlers) questions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	list, err := h.svc.QuestionStats(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]questionStatDTO, len(list))
	for i, s := range list {
		d := questionStatDTO{QuestionID: s.QuestionID, Type: s.Type, Text: s.Text, TextKK: s.TextKK,
			Weight: *hundredths(s.Weight), Issued: s.Issued, Answered: s.Answered, Correct: s.Correct, Partial: s.Partial,
			Options: make([]optionStatDTO, len(s.Options))}
		if s.Issued > 0 && s.Weight > 0 {
			// Проценты — с двумя знаками, как в итогах попыток.
			p := math.Round(float64(s.ScoreSum)*10000/float64(s.Weight*int64(s.Issued))) / 100
			d.Percent = &p
		}
		for j, o := range s.Options {
			d.Options[j] = optionStatDTO{ID: o.ID, Text: o.Text, TextKK: o.TextKK, Correct: o.Correct, Chosen: o.Chosen}
		}
		items[i] = d
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// writeReport отдаёт файл выгрузки отчёта.
func writeReport(w http.ResponseWriter, f service.ReportFile) {
	writeDownload(w, f.ContentType, f.Name, f.Data)
}

// personalExport — GET /reports/examinees/{examineeId}/export?format=pdf|xlsx (FR-RE-1).
func (h *reportHandlers) personalExport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "examineeId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	file, err := h.svc.PersonalExport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f, r.URL.Query().Get("format"))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, file)
}

// attemptExport — GET /attempts/{attemptId}/export?format=pdf|xlsx (FR-RP-3, FR-RE-1).
func (h *reportHandlers) attemptExport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "attemptId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	answers, err := queryAnswers(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	file, err := h.svc.AttemptExport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, r.URL.Query().Get("format"), answers)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, file)
}

// mineExport — GET /me/results/export: свои результаты в PDF (FR-RP-4).
func (h *reportHandlers) mineExport(w http.ResponseWriter, r *http.Request) {
	file, err := h.svc.MyResultsExport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, file)
}

// rowsFilter — отбор и сортировка таблицы тестируемых (FR-RJ-2): статус, поиск, сортировка.
func rowsFilter(r *http.Request, f *repo.ReportFilter) error {
	var err error
	if f.Sort, err = querySort(r, repo.ReportRowSorts, "full_name"); err != nil {
		return err
	}
	if f.Query, err = querySearch(r); err != nil {
		return err
	}
	if f.Status = r.URL.Query().Get("status"); f.Status != "" && !slices.Contains(repo.AssignmentStatuses, f.Status) {
		return apierr.ErrBadRequest.WithDetails(map[string]any{"param": "status"})
	}
	return nil
}

// groupFilter — фильтр отчёта и таблицы тестируемых для выгрузки.
func groupFilter(r *http.Request) (repo.ReportFilter, error) {
	f, err := reportFilter(r)
	if err != nil {
		return f, err
	}
	return f, rowsFilter(r, &f)
}

// projectExport — GET /reports/projects/{projectId}/export?format=pdf|xlsx (FR-RJ-1, FR-RJ-2, FR-RE-1).
func (h *reportHandlers) projectExport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "projectId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := groupFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	file, err := h.svc.ProjectExport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f, r.URL.Query().Get("format"))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, file)
}

// testExport — GET /reports/tests/{testId}/export?format=pdf|xlsx (FR-RJ-5, FR-RJ-7, FR-RE-1).
func (h *reportHandlers) testExport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := groupFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f.TestID = 0
	answers, err := queryAnswers(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	file, err := h.svc.TestExport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f, r.URL.Query().Get("format"), answers)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, file)
}

// queryAnswers — answers=true: выгрузка с правильными ответами (решение 125).
func queryAnswers(r *http.Request) (bool, error) {
	switch r.URL.Query().Get("answers") {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "answers"})
}

// annul — POST /attempts/annul (FR-AN-1): 204.
func (h *reportHandlers) annul(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AttemptIDs []int64 `json:"attempt_ids"`
		Reason     string  `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.Annul(r.Context(), PrincipalFrom(r.Context()), req.AttemptIDs, req.Reason); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// restore — POST /attempts/{attemptId}/restore (FR-AN-2): 204.
func (h *reportHandlers) restore(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "attemptId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.RestoreAttempt(r.Context(), PrincipalFrom(r.Context()), id, req.Reason); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// protocol — GET /reports/tests/{testId}/protocol (FR-RE-5): PDF по отбору вкладки «Результаты»
// (период назначений, учебная группа, подразделение).
func (h *reportHandlers) protocol(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f, err := reportFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f.TestID, f.ProjectID = 0, 0
	file, err := h.svc.ProtocolExport(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeReport(w, file)
}
