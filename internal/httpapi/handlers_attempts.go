package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// Прохождение тестирования (разд. 4.9). Ответы собираются из отдельных структур, а не из
// строк базы: наружу не должно уйти ни ID из банка, ни признака правильности (FR-AC-4).

type attemptHandlers struct{ svc *service.Attempts }

type attemptDTO struct {
	ID           int64         `json:"id"`
	AssignmentID int64         `json:"assignment_id"`
	Number       int           `json:"number"`
	Status       string        `json:"status"`
	Lang         string        `json:"lang"`
	Name         string        `json:"name"`
	StartedAt    time.Time     `json:"started_at"`
	DeadlineAt   time.Time     `json:"deadline_at"`
	ServerNow    time.Time     `json:"server_now"`
	FinishedAt   *time.Time    `json:"finished_at"`
	FinishReason *string       `json:"finish_reason"`
	LastSeq      int           `json:"last_seq"`
	Questions    []positionDTO `json:"questions"`
}

type positionDTO struct {
	Position int    `json:"position"`
	Status   string `json:"status"`
	Flagged  bool   `json:"flagged"`
}

// localizedName — название на языке попытки, а без него — на другом.
func localizedName(a repo.Attempt) string {
	first, second := a.Name, a.NameKK
	if a.Lang == "kk" {
		first, second = second, first
	}
	if first == nil {
		first = second
	}
	if first == nil {
		return ""
	}
	return *first
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func toAttempt(v service.AttemptView) attemptDTO {
	d := attemptDTO{
		ID: v.ID, AssignmentID: v.AssignmentID, Number: v.Number, Status: v.Status, Lang: v.Lang,
		Name: localizedName(v.Attempt), StartedAt: v.StartedAt.UTC(), DeadlineAt: v.DeadlineAt.UTC(),
		ServerNow: v.Now.UTC(), FinishedAt: utcPtr(v.FinishedAt), FinishReason: v.FinishReason,
		Questions: make([]positionDTO, len(v.Questions)),
	}
	for i, q := range v.Questions {
		d.Questions[i] = positionDTO{Position: q.Position, Status: q.Status, Flagged: q.Flagged}
		d.LastSeq = max(d.LastSeq, q.LastSeq)
	}
	return d
}

// questionStateDTO — что с вопросом после действия.
type questionStateDTO struct {
	Position     int       `json:"position"`
	Status       string    `json:"status"`
	Flagged      bool      `json:"flagged"`
	SelectedKeys []string  `json:"selected_keys"`
	LastSeq      int       `json:"last_seq"`
	DeadlineAt   time.Time `json:"deadline_at"`
	ServerNow    time.Time `json:"server_now"`
}

type issuedDTO struct {
	questionStateDTO
	Type    string      `json:"type"`
	Text    string      `json:"text"`
	Options []optionOut `json:"options"`
	Images  []imageOut  `json:"images"`
}

type optionOut struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type imageOut struct {
	N      int `json:"n"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func toQuestionState(v service.QuestionView) questionStateDTO {
	q := v.Question
	keys := []string{}
	for i, id := range q.OptionOrder {
		for _, selected := range q.Selected {
			if id == selected {
				keys = append(keys, q.OptionKeys[i])
			}
		}
	}
	return questionStateDTO{
		Position: q.Position, Status: q.Status, Flagged: q.Flagged, SelectedKeys: keys, LastSeq: q.LastSeq,
		DeadlineAt: v.Deadline.UTC(), ServerNow: v.Now.UTC(),
	}
}

func toIssued(v service.QuestionView) issuedDTO {
	d := issuedDTO{
		questionStateDTO: toQuestionState(v), Type: v.Content.Type, Text: v.Content.Text,
		Options: make([]optionOut, len(v.Question.OptionOrder)), Images: make([]imageOut, len(v.Content.Images)),
	}
	for i, id := range v.Question.OptionOrder {
		d.Options[i] = optionOut{Key: v.Question.OptionKeys[i], Text: v.Content.Options[id].Text}
	}
	for i, x := range v.Content.Images {
		d.Images[i] = imageOut(x)
	}
	return d
}

type resultDTO struct {
	AttemptID    int64     `json:"attempt_id"`
	Number       int       `json:"number"`
	Name         string    `json:"name"`
	Lang         string    `json:"lang"`
	FinishedAt   time.Time `json:"finished_at"`
	FinishReason string    `json:"finish_reason"`
	Visibility   string    `json:"visibility"`
	Annulled     bool      `json:"annulled"`
	// Дальше — только то, что открывает настройка тестирования (FR-T-10).
	Score     *float64 `json:"score,omitempty"`
	MaxScore  *float64 `json:"max_score,omitempty"`
	Percent   *float64 `json:"percent,omitempty"`
	Passed    *bool    `json:"passed,omitempty"`
	SpentSec  *int     `json:"spent_sec,omitempty"`
	PassMode  string   `json:"pass_mode,omitempty"`
	PassScore *float64 `json:"pass_score,omitempty"`
	// Mistakes — только при разборе (FR-T-10); пустой список — разбор без ошибок, поэтому указатель:
	// omitempty у среза выбросил бы и его.
	Mistakes *[]mistakeDTO `json:"mistakes,omitempty"`
	// Действующий сертификат (FR-RE-6, решение 130).
	Certificate *certificateRefDTO `json:"certificate,omitempty"`
}

type mistakeDTO struct {
	Position    int            `json:"position"`
	Type        string         `json:"type"`
	Text        string         `json:"text"`
	Options     []reviewOption `json:"options"`
	Explanation *string        `json:"explanation"`
	HasImages   bool           `json:"has_images"`
}

type reviewOption struct {
	Key      string `json:"key"`
	Text     string `json:"text"`
	Selected bool   `json:"selected"`
	Correct  *bool  `json:"correct,omitempty"`
}

func hundredths(v int64) *float64 {
	f := float64(v) / 100
	return &f
}

func toResult(v service.ResultView) resultDTO {
	d := resultDTO{
		AttemptID: v.ID, Number: v.Number, Name: localizedName(v.Attempt), Lang: v.Lang,
		FinishedAt: v.FinishedAt.UTC(), FinishReason: *v.FinishReason, Visibility: v.Visibility, Annulled: v.Annulled,
	}
	// Аннулированный результат — без баллов (FR-AN-5).
	if v.Visibility == service.ResultNone || v.Annulled {
		return d
	}
	spent := int(v.FinishedAt.Sub(v.StartedAt) / time.Second)
	d.Score, d.MaxScore, d.Percent = hundredths(*v.Score), hundredths(*v.MaxScore), hundredths(*v.Percent)
	d.Passed, d.SpentSec, d.PassMode, d.PassScore = v.Passed, &spent, v.PassMode, hundredths(v.PassScore)
	if v.Certificate != nil {
		d.Certificate = &certificateRefDTO{ID: v.Certificate.ID, Number: v.Certificate.Number}
	}
	if v.Mistakes == nil {
		return d
	}
	list := make([]mistakeDTO, 0, len(v.Mistakes))
	for _, x := range v.Mistakes {
		m := mistakeDTO{
			Position: x.Position, Type: x.Type, Text: x.Text, Explanation: x.Explanation, HasImages: x.HasImages,
			Options: make([]reviewOption, len(x.Options)),
		}
		for i, o := range x.Options {
			m.Options[i] = reviewOption(o)
		}
		list = append(list, m)
	}
	d.Mistakes = &list
	return d
}

func clientMeta(r *http.Request) service.ClientMeta {
	return service.ClientMeta{IP: clientIPFrom(r.Context()), UserAgent: r.UserAgent()}
}

// attemptPath — номер попытки и, если маршрут о вопросе, позиция.
func attemptPath(r *http.Request, question bool) (id int64, position int, err error) {
	if id, err = pathID(r, "attemptId"); err != nil || !question {
		return id, 0, err
	}
	n, err := pathID(r, "position")
	if err == nil && n > maxPosition {
		err = apierr.ErrNotFound
	}
	return id, int(n), err
}

// maxPosition — позиции хранятся в smallint.
const maxPosition = 32767

// start — POST /me/assignments/{assignmentId}/attempts: 201 — начата, 200 — уже шла.
func (h *attemptHandlers) start(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "assignmentId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Lang string `json:"lang"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	v, created, err := h.svc.Start(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, req.Lang)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	WriteJSON(w, status, toAttempt(v))
}

func (h *attemptHandlers) state(w http.ResponseWriter, r *http.Request) {
	id, _, err := attemptPath(r, false)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	v, err := h.svc.State(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toAttempt(v))
}

func (h *attemptHandlers) issue(w http.ResponseWriter, r *http.Request) {
	id, position, err := attemptPath(r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	v, err := h.svc.Issue(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, position)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toIssued(v))
}

// maxSeq — номера запросов хранятся в integer.
const maxSeq = 1<<31 - 1

func (h *attemptHandlers) answer(w http.ResponseWriter, r *http.Request) {
	id, position, err := attemptPath(r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Keys []string `json:"keys"`
		Seq  int      `json:"seq"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	fields := map[string]string{}
	if req.Keys == nil {
		fields["keys"] = "required"
	}
	if req.Seq < 1 || req.Seq > maxSeq {
		fields["seq"] = "invalid"
	}
	if len(fields) > 0 {
		WriteError(w, r, apierr.FieldErrors(fields))
		return
	}
	v, err := h.svc.Answer(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, position, req.Keys, req.Seq)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toQuestionState(v))
}

func (h *attemptHandlers) skip(w http.ResponseWriter, r *http.Request) {
	id, position, err := attemptPath(r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Seq int `json:"seq"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.Seq < 1 || req.Seq > maxSeq {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"seq": "invalid"}))
		return
	}
	v, err := h.svc.Skip(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, position, req.Seq)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toQuestionState(v))
}

func (h *attemptHandlers) flag(w http.ResponseWriter, r *http.Request) {
	id, position, err := attemptPath(r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Flagged *bool `json:"flagged"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.Flagged == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"flagged": "required"}))
		return
	}
	v, err := h.svc.Flag(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id, position, *req.Flagged)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toQuestionState(v))
}

// image — картинка выданного вопроса: адрес содержит только номера (FR-AC-8).
func (h *attemptHandlers) image(w http.ResponseWriter, r *http.Request) {
	id, position, err := attemptPath(r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	n, err := pathID(r, "n")
	if err != nil || n > maxPosition {
		WriteError(w, r, apierr.ErrNotFound)
		return
	}
	mime, data, err := h.svc.Image(r.Context(), PrincipalFrom(r.Context()), id, position, int(n))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	header := w.Header()
	// После попытки картинка не должна оставаться даже в кеше браузера.
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Type", mime)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("Content-Disposition", "inline")
	// Не XSS: тип — только картиночный, определён по содержимому при загрузке (FR-IMG-4).
	_, _ = w.Write(data) //nolint:gosec // G705: байты картинки, см. выше
}

func (h *attemptHandlers) finish(w http.ResponseWriter, r *http.Request) {
	id, _, err := attemptPath(r, false)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	v, err := h.svc.Finish(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toAttempt(v))
}

func (h *attemptHandlers) result(w http.ResponseWriter, r *http.Request) {
	id, _, err := attemptPath(r, false)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	v, err := h.svc.Result(r.Context(), PrincipalFrom(r.Context()), clientMeta(r), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toResult(v))
}
