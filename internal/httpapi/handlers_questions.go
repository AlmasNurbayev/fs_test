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
	Text      *string `json:"text"`
	TextKK    *string `json:"text_kk"`
	IsCorrect bool    `json:"is_correct"`
}

type questionSummaryDTO struct {
	ID                int64      `json:"id"`
	TopicID           int64      `json:"topic_id"`
	TopicName         string     `json:"topic_name"`
	OwnerClientID     *int64     `json:"owner_client_id"`
	OwnerName         *string    `json:"owner_name"`
	Type              string     `json:"type"`
	Text              *string    `json:"text"`
	TextKK            *string    `json:"text_kk"`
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
	OptionsCount      int        `json:"options_count"`
	ImagesCount       int        `json:"images_count"`
	SourceQuestionID  *int64     `json:"source_question_id"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type questionDTO struct {
	questionSummaryDTO
	Explanation   *string     `json:"explanation"`
	ExplanationKK *string     `json:"explanation_kk"`
	Options       []optionDTO `json:"options"`
	Images        []imageDTO  `json:"images"`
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
		Type: q.Type, Text: q.Text, TextKK: q.TextKK, Weight: q.Weight, Difficulty: q.Difficulty,
		SoftwareID: q.SoftwareID, SoftwareShortName: q.SoftwareShortName,
		VersionFromID: q.VersionFromID, VersionToID: q.VersionToID,
		VersionFrom: versionText(q.VersionFrom), VersionTo: versionText(q.VersionTo),
		IsActive: q.IsActive, OptionsCount: q.OptionsCount, ImagesCount: q.ImagesCount, SourceQuestionID: q.SourceQuestionID,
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
	images := make([]imageDTO, 0, len(q.Images))
	for _, i := range q.Images {
		images = append(images, toImage(i))
	}
	return questionDTO{
		questionSummaryDTO: toQuestionSummary(q), Explanation: q.Explanation, ExplanationKK: q.ExplanationKK,
		Options: options, Images: images,
	}
}

type questionReq struct {
	TopicID       int64       `json:"topic_id"`
	Type          string      `json:"type"`
	Text          *string     `json:"text"`
	Weight        *float64    `json:"weight"`
	Difficulty    *int        `json:"difficulty"`
	Explanation   *string     `json:"explanation"`
	TextKK        *string     `json:"text_kk"`
	ExplanationKK *string     `json:"explanation_kk"`
	SoftwareID    *int64      `json:"software_id"`
	VersionFromID *int64      `json:"version_from_id"`
	VersionToID   *int64      `json:"version_to_id"`
	IsActive      *bool       `json:"is_active"`
	Options       []optionDTO `json:"options"`
	ImageIDs      *[]int64    `json:"image_ids"`
}

// readQuestion разбирает тело запроса; вес по умолчанию 1, новый вопрос активен (FR-Q-1).
// При изменении (full) активность и картинки обязательны, чтобы не сбросить их молча.
func readQuestion(w http.ResponseWriter, r *http.Request, full bool) (service.QuestionInput, error) {
	var req questionReq
	if err := decodeJSON(w, r, &req); err != nil {
		return service.QuestionInput{}, err
	}
	errs := map[string]string{}
	if req.TopicID < 1 {
		errs["topic_id"] = "required"
	}
	if full && req.IsActive == nil {
		errs["is_active"] = "required"
	}
	if full && req.ImageIDs == nil {
		errs["image_ids"] = "required"
	}
	if len(errs) > 0 {
		return service.QuestionInput{}, apierr.FieldErrors(errs)
	}
	in := service.QuestionInput{
		TopicID: req.TopicID, IsActive: req.IsActive == nil || *req.IsActive,
		QuestionContent: repo.QuestionContent{
			Type: req.Type, Text: req.Text, Weight: 1, Difficulty: req.Difficulty, Explanation: req.Explanation,
			TextKK: req.TextKK, ExplanationKK: req.ExplanationKK,
			SoftwareID: req.SoftwareID, VersionFromID: req.VersionFromID, VersionToID: req.VersionToID,
		},
	}
	if req.Weight != nil {
		in.Weight = *req.Weight
	}
	if req.ImageIDs != nil {
		in.ImageIDs = *req.ImageIDs
	}
	for _, o := range req.Options {
		in.Options = append(in.Options, repo.Option(o))
	}
	return in, nil
}

// questionFilter разбирает фильтры, поиск, сортировку и страницу списка (FR-Q-5, NFR-P-5).
func questionFilter(r *http.Request) (f repo.QuestionFilter, err error) {
	bad := func(name string) error { return apierr.ErrBadRequest.WithDetails(map[string]any{"param": name}) }
	query := r.URL.Query()
	if query.Get("owner") != "" {
		if f.OwnerClientID, err = parseOwner(r); err != nil {
			return f, err
		}
		f.ByOwner = true
	}
	if s := query.Get("topic_id"); s != "" {
		if f.TopicID, err = strconv.ParseInt(s, 10, 64); err != nil || f.TopicID < 1 {
			return f, bad("topic_id")
		}
	}
	subtopics, err := queryBool(r, "subtopics")
	if err != nil {
		return f, err
	}
	f.Subtopics = subtopics != nil && *subtopics
	switch f.Type = query.Get("type"); f.Type {
	case "", service.QuestionSingle, service.QuestionMulti:
	default:
		return f, bad("type")
	}
	if query.Get("difficulty") != "" {
		n, err := queryInt(r, "difficulty", 0, 0, 3)
		if err != nil {
			return f, err
		}
		f.Difficulty = &n
	}
	if f.IsActive, err = queryBool(r, "is_active"); err != nil {
		return f, err
	}
	if f.Used, err = queryBool(r, "used"); err != nil {
		return f, err
	}
	if f.HasImage, err = queryBool(r, "has_image"); err != nil {
		return f, err
	}
	switch f.Languages = query.Get("languages"); f.Languages {
	case "", repo.LanguagesBoth, string(repo.LangRU), string(repo.LangKK):
	default:
		return f, bad("languages")
	}
	if f.Search, err = querySearch(r); err != nil {
		return f, err
	}
	if f.Sort, err = querySort(r, repo.QuestionSorts, "id"); err != nil {
		return f, err
	}
	f.Page, err = queryPage(r)
	return f, err
}

// list — GET /questions (FR-Q-5).
func (h *questionHandlers) list(w http.ResponseWriter, r *http.Request) {
	f, err := questionFilter(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.List(r.Context(), PrincipalFrom(r.Context()), f)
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

type bulkReq struct {
	Action  string  `json:"action"`
	IDs     []int64 `json:"ids"`
	TopicID *int64  `json:"topic_id"`
}

// bulk — POST /questions/bulk: перенос, отключение, удаление (FR-Q-5).
func (h *questionHandlers) bulk(w http.ResponseWriter, r *http.Request) {
	var req bulkReq
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	in := service.BulkInput{Action: req.Action, IDs: req.IDs}
	if req.TopicID != nil {
		in.TopicID = *req.TopicID
	}
	changed, err := h.svc.Bulk(r.Context(), PrincipalFrom(r.Context()), in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"changed": changed})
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

type historyItemDTO struct {
	ID               int64     `json:"id"`
	At               time.Time `json:"at"`
	UserID           *int64    `json:"user_id"`
	UserName         *string   `json:"user_name"`
	Action           string    `json:"action"`
	Changed          []string  `json:"changed"`
	TopicID          *int64    `json:"topic_id"`
	ImportID         *int64    `json:"import_id"`
	SourceQuestionID *int64    `json:"source_question_id"`
}

// history — GET /questions/{questionId}/history: кто и когда создавал и менял вопрос (FR-AUD-1).
func (h *questionHandlers) history(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "questionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	items, err := h.svc.History(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	out := make([]historyItemDTO, 0, len(items))
	for _, i := range items {
		out = append(out, historyItemDTO{ID: i.ID, At: i.At, UserID: i.UserID, UserName: i.UserName, Action: i.Action, Changed: i.Changed,
			TopicID: i.TopicID, ImportID: i.ImportID, SourceQuestionID: i.SourceQuestionID})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}
