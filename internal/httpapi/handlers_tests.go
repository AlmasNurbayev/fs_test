package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// Обработчики тестирований (FR-T-1, FR-T-2, FR-T-4, FR-T-16).
type testHandlers struct {
	svc *service.Tests
}

type testSummaryDTO struct {
	ID              int64      `json:"id"`
	ProjectID       int64      `json:"project_id"`
	ProjectName     string     `json:"project_name"`
	ClientID        int64      `json:"client_id"`
	ClientName      string     `json:"client_name"`
	Name            *string    `json:"name"`
	NameKK          *string    `json:"name_kk"`
	LangRU          bool       `json:"lang_ru"`
	LangKK          bool       `json:"lang_kk"`
	Status          string     `json:"status"`
	QuestionCount   int        `json:"question_count"`
	FirstAssignedAt *time.Time `json:"first_assigned_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type testRuleDTO struct {
	TopicID          int64   `json:"topic_id"`
	IncludeSubtopics bool    `json:"include_subtopics"`
	QuestionCount    int     `json:"question_count"`
	TopicName        string  `json:"topic_name"`
	TopicNameKK      *string `json:"topic_name_kk"`
	OwnerClientID    *int64  `json:"owner_client_id"`
	TopicActive      bool    `json:"topic_active"`
}

type rulePoolDTO struct {
	Needed int `json:"needed"`
	RU     int `json:"ru"`
	KK     int `json:"kk"`
}

type testPoolDTO struct {
	ReserveRatio float64       `json:"reserve_ratio"`
	TotalNeeded  int           `json:"total_needed"`
	RU           int           `json:"ru"`
	KK           int           `json:"kk"`
	Rules        []rulePoolDTO `json:"rules"`
	// Вопросы набора и почему какие-то не будут выданы; у тестирования по темам пусто.
	Questions []listQuestionDTO `json:"questions"`
}

type listQuestionDTO struct {
	ID            int64   `json:"id"`
	Text          *string `json:"text"`
	TextKK        *string `json:"text_kk"`
	TopicName     string  `json:"topic_name"`
	OwnerClientID *int64  `json:"owner_client_id"`
	Problem       *string `json:"problem"`
}

type testDTO struct {
	testSummaryDTO
	QuestionSource    string        `json:"question_source"`
	ListCount         *int          `json:"list_count"`
	ProjectActive     bool          `json:"project_active"`
	Description       *string       `json:"description"`
	DescriptionKK     *string       `json:"description_kk"`
	SoftwareID        *int64        `json:"software_id"`
	SoftwareVersionID *int64        `json:"software_version_id"`
	SoftwareVersion   *string       `json:"software_version"` // «ЗУП 3.1»
	TimeLimitSec      *int          `json:"time_limit_sec"`
	PassMode          string        `json:"pass_mode"`
	PassScore         float64       `json:"pass_score"`
	MaxAttempts       int           `json:"max_attempts"`
	ShuffleQuestions  bool          `json:"shuffle_questions"`
	ShuffleOptions    bool          `json:"shuffle_options"`
	ResultVisibility  string        `json:"result_visibility"`
	IssueCertificate  bool          `json:"issue_certificate"`
	Rules             []testRuleDTO `json:"rules"`
	Pool              testPoolDTO   `json:"pool"`
}

func toTestSummary(t repo.Test) testSummaryDTO {
	d := testSummaryDTO{
		ID: t.ID, ProjectID: t.ProjectID, ProjectName: t.ProjectName, ClientID: t.ClientID, ClientName: t.ClientName, Name: t.Name, NameKK: t.NameKK,
		LangRU: t.LangRU, LangKK: t.LangKK, Status: t.Status, QuestionCount: t.QuestionCount,
		CreatedAt: t.CreatedAt.UTC(), UpdatedAt: t.UpdatedAt.UTC(),
	}
	if t.FirstAssignedAt != nil {
		at := t.FirstAssignedAt.UTC()
		d.FirstAssignedAt = &at
	}
	return d
}

func toTestPool(p service.TestPool) testPoolDTO {
	d := testPoolDTO{
		ReserveRatio: p.ReserveRatio, TotalNeeded: p.TotalNeeded, RU: p.Total.RU, KK: p.Total.KK,
		Rules: make([]rulePoolDTO, len(p.Rules)), Questions: make([]listQuestionDTO, len(p.Questions)),
	}
	for i, q := range p.Questions {
		d.Questions[i] = listQuestionDTO(q)
	}
	for i, r := range p.Rules {
		d.Rules[i] = rulePoolDTO{Needed: r.Needed, RU: r.RU, KK: r.KK}
	}
	return d
}

func toTest(c service.TestCard) testDTO {
	t := c.Test
	d := testDTO{
		testSummaryDTO: toTestSummary(t), ProjectActive: t.ProjectActive, QuestionSource: t.Source, ListCount: t.ListCount,
		Description: t.Description, DescriptionKK: t.DescriptionKK,
		SoftwareID: t.SoftwareID, SoftwareVersionID: t.SoftwareVersionID, TimeLimitSec: t.TimeLimitSec,
		PassMode: t.PassMode, PassScore: t.PassScore, MaxAttempts: t.MaxAttempts,
		ShuffleQuestions: t.ShuffleQuestions, ShuffleOptions: t.ShuffleOptions,
		ResultVisibility: t.ResultVisibility, IssueCertificate: t.IssueCertificate,
		Rules: make([]testRuleDTO, len(c.Rules)), Pool: toTestPool(c.Pool),
	}
	if v := versionText(t.Version); v != nil && t.SoftwareShortName != nil {
		label := *t.SoftwareShortName + " " + *v
		d.SoftwareVersion = &label
	}
	for i, r := range c.Rules {
		d.Rules[i] = testRuleDTO{
			TopicID: r.TopicID, IncludeSubtopics: r.IncludeSubtopics, QuestionCount: r.QuestionCount,
			TopicName: r.TopicName, TopicNameKK: r.TopicNameKK, OwnerClientID: r.OwnerClientID, TopicActive: r.TopicActive,
		}
	}
	return d
}

type testRuleReq struct {
	TopicID          int64 `json:"topic_id"`
	IncludeSubtopics bool  `json:"include_subtopics"`
	QuestionCount    int   `json:"question_count"`
}

func toRules(list []testRuleReq) []repo.TestRule {
	rules := make([]repo.TestRule, len(list))
	for i, r := range list {
		rules[i] = repo.TestRule{TopicID: r.TopicID, IncludeSubtopics: r.IncludeSubtopics, QuestionCount: r.QuestionCount}
	}
	return rules
}

type testReq struct {
	Name              *string       `json:"name"`
	NameKK            *string       `json:"name_kk"`
	Description       *string       `json:"description"`
	DescriptionKK     *string       `json:"description_kk"`
	LangRU            bool          `json:"lang_ru"`
	LangKK            bool          `json:"lang_kk"`
	SoftwareVersionID *int64        `json:"software_version_id"`
	TimeLimitSec      *int          `json:"time_limit_sec"`
	PassMode          string        `json:"pass_mode"`
	PassScore         *float64      `json:"pass_score"`
	MaxAttempts       int           `json:"max_attempts"`
	ShuffleQuestions  bool          `json:"shuffle_questions"`
	ShuffleOptions    bool          `json:"shuffle_options"`
	ResultVisibility  string        `json:"result_visibility"`
	IssueCertificate  bool          `json:"issue_certificate"`
	Rules             []testRuleReq `json:"rules"`
	QuestionSource    string        `json:"question_source"`
	ListCount         *int          `json:"list_count"`
	QuestionIDs       []int64       `json:"question_ids"`
}

func (r testReq) input() (service.TestInput, error) {
	if r.PassScore == nil {
		return service.TestInput{}, apierr.FieldErrors(map[string]string{"pass_score": "required"})
	}
	return service.TestInput{
		TestFields: repo.TestFields{
			Name: r.Name, NameKK: r.NameKK, Description: r.Description, DescriptionKK: r.DescriptionKK,
			LangRU: r.LangRU, LangKK: r.LangKK, SoftwareVersionID: r.SoftwareVersionID, TimeLimitSec: r.TimeLimitSec,
			PassMode: r.PassMode, PassScore: *r.PassScore, MaxAttempts: r.MaxAttempts,
			ShuffleQuestions: r.ShuffleQuestions, ShuffleOptions: r.ShuffleOptions,
			ResultVisibility: r.ResultVisibility, IssueCertificate: r.IssueCertificate,
			Source: r.QuestionSource, ListCount: r.ListCount,
		},
		Rules: toRules(r.Rules), QuestionIDs: r.QuestionIDs,
	}, nil
}

// list — GET /tests?project_id=&client_id=&q=&status= (NFR-P-5); status=current — всё, кроме архива.
func (h *testHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	sort, err := querySort(r, repo.TestSorts, "name")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	f := repo.TestFilter{Sort: sort, Page: page, Status: r.URL.Query().Get("status")}
	switch f.Status {
	case "", "draft", "published", "archived", "current":
	default:
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "status"}))
		return
	}
	if s := r.URL.Query().Get("project_id"); s != "" {
		if f.ProjectID, err = strconv.ParseInt(s, 10, 64); err != nil || f.ProjectID < 1 {
			WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "project_id"}))
			return
		}
	}
	if s := r.URL.Query().Get("client_id"); s != "" {
		if f.ClientID, err = strconv.ParseInt(s, 10, 64); err != nil || f.ClientID < 1 {
			WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "client_id"}))
			return
		}
	}
	if f.Query, err = querySearch(r); err != nil {
		WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), f)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]testSummaryDTO, 0, len(list))
	for _, t := range list {
		items = append(items, toTestSummary(t))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// create — POST /tests: черновик тестирования проекта.
func (h *testHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID int64 `json:"project_id"`
		testReq
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.ProjectID < 1 {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"project_id": "required"}))
		return
	}
	in, err := req.input()
	if err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.svc.Create(r.Context(), PrincipalFrom(r.Context()), req.ProjectID, in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toTest(c))
}

// preview — POST /tests/preview: подсчёт вопросов для ещё не сохранённых правил (FR-T-16).
func (h *testHandlers) preview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID         int64         `json:"project_id"`
		SoftwareVersionID *int64        `json:"software_version_id"`
		Rules             []testRuleReq `json:"rules"`
		QuestionIDs       []int64       `json:"question_ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.ProjectID < 1 {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"project_id": "required"}))
		return
	}
	pool, err := h.svc.Preview(r.Context(), PrincipalFrom(r.Context()), req.ProjectID, req.SoftwareVersionID,
		toRules(req.Rules), req.QuestionIDs)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toTestPool(pool))
}

// get — GET /tests/{testId}.
func (h *testHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toTest(c))
}

// update — PUT /tests/{testId}: только пока тестирование не назначалось (FR-T-14).
func (h *testHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req testReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	in, err := req.input()
	if err != nil {
		WriteError(w, r, err)
		return
	}
	c, err := h.svc.Update(r.Context(), PrincipalFrom(r.Context()), id, in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toTest(c))
}

// transition — POST /tests/{testId}/publish|unpublish|archive|restore (FR-T-12, FR-T-14).
func (h *testHandlers) transition(
	do func(context.Context, *auth.Principal, int64) (service.TestCard, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "testId")
		if err != nil {
			WriteError(w, r, err)
			return
		}
		c, err := do(r.Context(), PrincipalFrom(r.Context()), id)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		WriteJSON(w, http.StatusOK, toTest(c))
	}
}

// copyTest — POST /tests/{testId}/copy: черновик-копия в этом или другом проекте (FR-T-13).
func (h *testHandlers) copyTest(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		ProjectID int64 `json:"project_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.ProjectID < 1 {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"project_id": "required"}))
		return
	}
	c, err := h.svc.Copy(r.Context(), PrincipalFrom(r.Context()), id, req.ProjectID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toTest(c))
}

// remove — DELETE /tests/{testId}: только ни разу не назначенное.
func (h *testHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "testId")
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
