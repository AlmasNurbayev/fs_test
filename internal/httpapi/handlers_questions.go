package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type questionHandlers struct {
	svc *service.Questions
}

type optionDTO struct {
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

type questionSummaryDTO struct {
	ID                int64      `json:"id"`
	TopicID           int64      `json:"topic_id"`
	TopicName         string     `json:"topic_name"`
	OwnerClientID     *int64     `json:"owner_client_id"`
	OwnerName         *string    `json:"owner_name"`
	Type              string     `json:"type"`
	Text              string     `json:"text"`
	Weight            float64    `json:"weight"`
	Difficulty        *int       `json:"difficulty"`
	SoftwareID        *int64     `json:"software_id"`
	SoftwareShortName *string    `json:"software_short_name"`
	VersionFromID     *int64     `json:"version_from_id"`
	VersionToID       *int64     `json:"version_to_id"`
	VersionFrom       *string    `json:"version_from"`
	VersionTo         *string    `json:"version_to"`
	IsActive          bool       `json:"is_active"`
	FirstUsedAt       *time.Time `json:"first_used_at"`
	HasTranslation    bool       `json:"has_translation"`
	OptionsCount      int        `json:"options_count"`
	SourceQuestionID  *int64     `json:"source_question_id"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type questionDTO struct {
	questionSummaryDTO
	Explanation *string     `json:"explanation"`
	Options     []optionDTO `json:"options"`
}

func versionText(v *repo.VersionRef) *string {
	if v == nil {
		return nil
	}
	s := service.VersionLabel(v.Major, v.Minor, v.Release)
	return &s
}

func toQuestionSummary(q repo.Question) questionSummaryDTO {
	d := questionSummaryDTO{
		ID: q.ID, TopicID: q.TopicID, TopicName: q.TopicName, OwnerClientID: q.OwnerClientID, OwnerName: q.OwnerName,
		Type: q.Type, Text: q.Text, Weight: q.Weight, Difficulty: q.Difficulty,
		SoftwareID: q.SoftwareID, SoftwareShortName: q.SoftwareShortName,
		VersionFromID: q.VersionFromID, VersionToID: q.VersionToID,
		VersionFrom: versionText(q.VersionFrom), VersionTo: versionText(q.VersionTo),
		IsActive: q.IsActive, HasTranslation: q.HasTranslation, OptionsCount: q.OptionsCount, SourceQuestionID: q.SourceQuestionID,
		CreatedAt: q.CreatedAt.UTC(), UpdatedAt: q.UpdatedAt.UTC(),
	}
	if q.FirstUsedAt != nil {
		t := q.FirstUsedAt.UTC()
		d.FirstUsedAt = &t
	}
	return d
}

func toQuestion(q repo.Question) questionDTO {
	options := make([]optionDTO, 0, len(q.Options))
	for _, o := range q.Options {
		options = append(options, optionDTO(o))
	}
	return questionDTO{questionSummaryDTO: toQuestionSummary(q), Explanation: q.Explanation, Options: options}
}

type questionReq struct {
	TopicID       int64       `json:"topic_id"`
	Type          string      `json:"type"`
	Text          string      `json:"text"`
	Weight        *float64    `json:"weight"`
	Difficulty    *int        `json:"difficulty"`
	Explanation   *string     `json:"explanation"`
	SoftwareID    *int64      `json:"software_id"`
	VersionFromID *int64      `json:"version_from_id"`
	VersionToID   *int64      `json:"version_to_id"`
	IsActive      *bool       `json:"is_active"`
	Options       []optionDTO `json:"options"`
}

// readQuestion разбирает тело запроса; вес по умолчанию 1, новый вопрос активен (FR-Q-1).
func readQuestion(w http.ResponseWriter, r *http.Request, requireActive bool) (service.QuestionInput, error) {
	var req questionReq
	if err := decodeJSON(w, r, &req); err != nil {
		return service.QuestionInput{}, err
	}
	errs := map[string]string{}
	if req.TopicID < 1 {
		errs["topic_id"] = "required"
	}
	if requireActive && req.IsActive == nil {
		errs["is_active"] = "required"
	}
	if len(errs) > 0 {
		return service.QuestionInput{}, apierr.FieldErrors(errs)
	}
	in := service.QuestionInput{
		TopicID: req.TopicID, IsActive: req.IsActive == nil || *req.IsActive,
		QuestionContent: repo.QuestionContent{
			Type: req.Type, Text: req.Text, Weight: 1, Difficulty: req.Difficulty, Explanation: req.Explanation,
			SoftwareID: req.SoftwareID, VersionFromID: req.VersionFromID, VersionToID: req.VersionToID,
		},
	}
	if req.Weight != nil {
		in.Weight = *req.Weight
	}
	for _, o := range req.Options {
		in.Options = append(in.Options, repo.Option(o))
	}
	return in, nil
}

// list — GET /questions?topic_id= (FR-Q-5: фильтры и поиск — часть 2.2).
func (h *questionHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := queryPage(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	active, err := queryBool(r, "is_active")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var topicID int64
	if s := r.URL.Query().Get("topic_id"); s != "" {
		if topicID, err = strconv.ParseInt(s, 10, 64); err != nil || topicID < 1 {
			WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "topic_id"}))
			return
		}
	}
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()),
		repo.QuestionFilter{TopicID: topicID, IsActive: active, Page: page})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items := make([]questionSummaryDTO, 0, len(list))
	for _, q := range list {
		items = append(items, toQuestionSummary(q))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// create — POST /questions (FR-Q-4).
func (h *questionHandlers) create(w http.ResponseWriter, r *http.Request) {
	in, err := readQuestion(w, r, false)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	q, err := h.svc.Create(r.Context(), PrincipalFrom(r.Context()), in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toQuestion(q))
}

// get — GET /questions/{questionId}.
func (h *questionHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "questionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	q, err := h.svc.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toQuestion(q))
}

// update — PUT /questions/{questionId} (FR-Q-4, FR-Q-7).
func (h *questionHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "questionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	in, err := readQuestion(w, r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	q, err := h.svc.Update(r.Context(), PrincipalFrom(r.Context()), id, in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toQuestion(q))
}

// clone — POST /questions/{questionId}/clone (FR-Q-7).
func (h *questionHandlers) clone(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "questionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	q, err := h.svc.Clone(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toQuestion(q))
}

// remove — DELETE /questions/{questionId}: только неиспользованный (FR-Q-7).
func (h *questionHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "questionId")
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
