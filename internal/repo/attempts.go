package repo

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Attempt — попытка вместе с тем, что о тестировании нужно для её прохождения и подсчёта.
type Attempt struct {
	ID           int64
	AssignmentID int64
	Number       int
	LinkID       *int64
	Status       string
	Lang         string
	StartedAt    time.Time
	DeadlineAt   time.Time
	FinishedAt   *time.Time
	FinishReason *string
	// Итог в сотых долях; nil — попытка идёт.
	Score      *int64
	MaxScore   *int64
	Percent    *int64
	Passed     *bool
	Name       *string
	NameKK     *string
	PassMode   string
	PassScore  int64 // в сотых долях
	Visibility string
	Revoked    bool // отозвано назначение
	Annulled   bool // результат аннулирован (FR-AN-5)
}

const attemptSelect = `SELECT t.id, t.assignment_id, t.number, t.access_link_id, t.status, t.lang, t.started_at,
       t.deadline_at, t.finished_at, t.finish_reason, (t.score * 100)::bigint, (t.max_score * 100)::bigint,
       (t.percent * 100)::bigint, t.passed, x.name, x.name_kk, x.pass_mode, (x.pass_score * 100)::bigint,
       x.result_visibility, a.revoked_at IS NOT NULL, t.annulled_at IS NOT NULL
FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
JOIN tests x ON x.id = a.test_id`

func scanAttempt(row pgx.Row) (Attempt, error) {
	var a Attempt
	err := row.Scan(&a.ID, &a.AssignmentID, &a.Number, &a.LinkID, &a.Status, &a.Lang, &a.StartedAt,
		&a.DeadlineAt, &a.FinishedAt, &a.FinishReason, &a.Score, &a.MaxScore, &a.Percent, &a.Passed,
		&a.Name, &a.NameKK, &a.PassMode, &a.PassScore, &a.Visibility, &a.Revoked, &a.Annulled)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// LockAttempt блокирует строку попытки до конца транзакции: ответ и завершение не пересекаются.
func LockAttempt(ctx context.Context, q db.DBTX, id int64) (Attempt, error) {
	return scanAttempt(q.QueryRow(ctx, attemptSelect+` WHERE t.id = $1 FOR NO KEY UPDATE OF t`, id))
}

// LockMyAttempt — то же для тестируемого: только попытка сотрудника с учётной записью userID,
// а linkID ≠ 0 (сессия по ссылке) — только попытка этой ссылки (защита от IDOR).
func LockMyAttempt(ctx context.Context, q db.DBTX, id, userID, linkID int64) (Attempt, error) {
	return scanAttempt(q.QueryRow(ctx, attemptSelect+`
JOIN examinees e ON e.id = a.examinee_id
WHERE t.id = $1 AND e.user_id = $2 AND ($3 = 0 OR t.access_link_id = $3)
FOR NO KEY UPDATE OF t`, id, userID, linkID))
}

// ActiveAttemptID — идущая попытка назначения; 0 — нет.
func ActiveAttemptID(ctx context.Context, q db.DBTX, assignmentID int64) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `SELECT id FROM attempts WHERE assignment_id = $1 AND status = 'in_progress'`,
		assignmentID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// ActiveAttempts — идущие попытки назначений.
func ActiveAttempts(ctx context.Context, q db.DBTX, assignmentIDs []int64) ([]int64, error) {
	rows, err := q.Query(ctx, `SELECT id FROM attempts
WHERE assignment_id = ANY($1) AND status = 'in_progress' ORDER BY id`, assignmentIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// OverdueAttempts — идущие попытки с дедлайном раньше before (FR-AT-6).
func OverdueAttempts(ctx context.Context, q db.DBTX, before time.Time, limit int) ([]int64, error) {
	rows, err := q.Query(ctx, `SELECT id FROM attempts
WHERE status = 'in_progress' AND deadline_at < $1 ORDER BY deadline_at LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// StartTarget — назначение, по которому тестируемый начинает попытку.
type StartTarget struct {
	TestID       int64
	ClientID     int64
	StartsAt     *time.Time
	EndsAt       time.Time
	TimeZone     string
	AccessMethod string
	Total        int // сколько попыток дано
	Used         int
	Revoked      bool
	Position     *string // сотрудника на момент старта (FR-CL-8)
	Department   *string
}

// LockMyAssignment блокирует своё назначение: параллельные «Начать» идут по очереди (FR-AC-7).
func LockMyAssignment(ctx context.Context, q db.DBTX, id, userID int64) (StartTarget, error) {
	var t StartTarget
	err := q.QueryRow(ctx, `SELECT a.test_id, a.client_id, a.starts_at, a.ends_at, a.time_zone, a.access_method,
       a.max_attempts + a.extra_attempts, a.revoked_at IS NOT NULL, e.position, e.department
FROM assignments a JOIN examinees e ON e.id = a.examinee_id
WHERE a.id = $1 AND e.user_id = $2
FOR UPDATE OF a`, id, userID).Scan(&t.TestID, &t.ClientID, &t.StartsAt, &t.EndsAt, &t.TimeZone, &t.AccessMethod,
		&t.Total, &t.Revoked, &t.Position, &t.Department)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	// Отдельным запросом после блокировки: он видит попытку, созданную тем, кого ждали.
	err = q.QueryRow(ctx, `SELECT count(*) FROM attempts WHERE assignment_id = $1`, id).Scan(&t.Used)
	return t, err
}

// LinkSpent — по ссылке уже нельзя начать: отозвана или попытка по ней была.
func LinkSpent(ctx context.Context, q db.DBTX, linkID int64) (bool, error) {
	var spent bool
	err := q.QueryRow(ctx, `SELECT l.revoked_at IS NOT NULL
       OR EXISTS (SELECT 1 FROM attempts t WHERE t.access_link_id = l.id)
FROM access_links l WHERE l.id = $1`, linkID).Scan(&spent)
	return spent, err
}

// EraseLinkToken стирает токен использованной ссылки (решение 94).
func EraseLinkToken(ctx context.Context, q db.DBTX, linkID int64) error {
	_, err := q.Exec(ctx, `UPDATE access_links SET token = NULL WHERE id = $1`, linkID)
	return err
}

// SetLinkSessionsExpiry назначает срок действующим сессиям ссылки, не дольше maxAge от входа.
func SetLinkSessionsExpiry(ctx context.Context, q db.DBTX, linkID int64, until, now time.Time, maxAge time.Duration) error {
	_, err := q.Exec(ctx, `UPDATE auth_sessions SET expires_at = LEAST(created_at + $4::interval, $2::timestamptz)
WHERE access_link_id = $1 AND revoked_at IS NULL AND expires_at > $3`, linkID, until, now, maxAge)
	return err
}

// ShiftLinkSessions переносит срок сессий идущих по ссылке попыток вслед за их дедлайном
// (FR-AS-7): до дедлайна плюс window.
func ShiftLinkSessions(ctx context.Context, q db.DBTX, assignmentIDs []int64, window, maxAge time.Duration, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE auth_sessions s
SET expires_at = LEAST(s.created_at + $3::interval, t.deadline_at + $2::interval)
FROM attempts t
WHERE s.access_link_id = t.access_link_id AND t.assignment_id = ANY($1) AND t.status = 'in_progress'
  AND s.revoked_at IS NULL AND s.expires_at > $4`, assignmentIDs, window, maxAge, now)
	return err
}

// CandidateIDs — вопросы с текстом на языке lang, подходящие каждому правилу (FR-T-2), в
// порядке правил.
func CandidateIDs(ctx context.Context, q db.DBTX, clientID int64, versionID *int64, rules []TestRule, lang string) ([][]int64, error) {
	topics := make([]int64, len(rules))
	subtopics := make([]bool, len(rules))
	for i, r := range rules {
		topics[i], subtopics[i] = r.TopicID, r.IncludeSubtopics
	}
	rows, err := q.Query(ctx, candidates+`
SELECT idx, id FROM candidates WHERE CASE $6::text WHEN 'ru' THEN ru ELSE kk END ORDER BY idx, id`,
		topics, subtopics, clientID, versionID, nil, lang)
	if err != nil {
		return nil, err
	}
	out := make([][]int64, len(rules))
	var idx, id int64
	_, err = pgx.ForEachRow(rows, []any{&idx, &id}, func() error {
		out[idx-1] = append(out[idx-1], id)
		return nil
	})
	return out, err
}

// LockQuestionsForUse берёт общую блокировку строк вопросов (FOR SHARE) до конца транзакции
// старта и возвращает, сколько строк нашлось. Старты не мешают друг другу, а правка вопроса
// (LockQuestion) ждёт их фиксации и затем видит попытку: вопрос, попавший в попытку,
// неизменяем (FR-Q-7). Варианты читаются только после этой блокировки. Строки берутся в
// порядке id, как и у правок, чтобы не было взаимных ожиданий.
func LockQuestionsForUse(ctx context.Context, q db.DBTX, ids []int64) (int, error) {
	rows, err := q.Query(ctx, `SELECT id FROM questions WHERE id = ANY($1) ORDER BY id FOR SHARE`, ids)
	if err != nil {
		return 0, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	return len(found), err
}

// OptionIDs — варианты вопроса в исходном порядке.
type OptionIDs struct {
	IDs       []int64
	NoShuffle bool // FR-Q-9
}

// QuestionOptions — варианты вопросов.
func QuestionOptions(ctx context.Context, q db.DBTX, ids []int64) (map[int64]OptionIDs, error) {
	rows, err := q.Query(ctx, `SELECT q.id, q.no_shuffle, array_agg(o.id ORDER BY o.position)
FROM questions q JOIN answer_options o ON o.question_id = q.id
WHERE q.id = ANY($1) GROUP BY q.id`, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]OptionIDs{}
	var (
		id int64
		x  OptionIDs
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &x.NoShuffle, &x.IDs}, func() error {
		out[id] = OptionIDs{IDs: append([]int64(nil), x.IDs...), NoShuffle: x.NoShuffle}
		return nil
	})
	return out, err
}

// NewAttempt — то, что фиксируется при старте (FR-AT-4).
type NewAttempt struct {
	AssignmentID int64
	Number       int
	LinkID       *int64
	Lang         string
	StartedAt    time.Time
	DeadlineAt   time.Time
	Position     *string
	Department   *string
}

// NewAttemptQuestion — вопрос попытки: порядок вариантов и их ключи.
type NewAttemptQuestion struct {
	QuestionID  int64
	OptionOrder []int64
	OptionKeys  []string
}

// InsertAttempt сохраняет попытку с её вопросами.
func InsertAttempt(ctx context.Context, tx pgx.Tx, n NewAttempt, questions []NewAttemptQuestion) (int64, error) {
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO attempts (assignment_id, number, access_link_id, lang, started_at,
    deadline_at, examinee_position, examinee_department)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, n.AssignmentID, n.Number, n.LinkID, n.Lang, n.StartedAt,
		n.DeadlineAt, n.Position, n.Department).Scan(&id); err != nil {
		return 0, err
	}
	batch := &pgx.Batch{}
	for i, x := range questions {
		batch.Queue(`INSERT INTO attempt_questions (attempt_id, position, question_id, option_order, option_keys)
VALUES ($1, $2, $3, $4, $5)`, id, i+1, x.QuestionID, x.OptionOrder, x.OptionKeys)
	}
	return id, tx.SendBatch(ctx, batch).Close()
}

// AttemptQuestion — вопрос попытки и текущий ответ на него.
type AttemptQuestion struct {
	ID          int64
	Position    int
	QuestionID  int64
	OptionOrder []int64
	OptionKeys  []string
	Status      string
	Flagged     bool
	LastSeq     int
	Selected    []int64
}

const attemptQuestionSelect = `SELECT id, position, question_id, option_order, option_keys, status, flagged, last_seq,
       selected_option_ids FROM attempt_questions`

// AttemptQuestions — вопросы попытки по порядку.
func AttemptQuestions(ctx context.Context, q db.DBTX, attemptID int64) ([]AttemptQuestion, error) {
	rows, err := q.Query(ctx, attemptQuestionSelect+` WHERE attempt_id = $1 ORDER BY position`, attemptID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AttemptQuestion])
}

// AttemptQuestionAt — вопрос попытки по номеру позиции.
func AttemptQuestionAt(ctx context.Context, q db.DBTX, attemptID int64, position int) (AttemptQuestion, error) {
	rows, err := q.Query(ctx, attemptQuestionSelect+` WHERE attempt_id = $1 AND position = $2`, attemptID, position)
	if err != nil {
		return AttemptQuestion{}, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[AttemptQuestion])
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

// MarkIssued — первая выдача вопроса (FR-AC-2).
func MarkIssued(ctx context.Context, q db.DBTX, id int64, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE attempt_questions SET status = 'issued', issued_at = $2
WHERE id = $1 AND status = 'not_issued'`, id, now)
	return err
}

// SaveAnswer записывает ответ или пропуск; пустой selected — ответа нет.
func SaveAnswer(ctx context.Context, q db.DBTX, id int64, status string, selected []int64, seq int, now time.Time) error {
	var answered *time.Time
	if len(selected) == 0 {
		selected = nil
	} else {
		answered = &now
	}
	_, err := q.Exec(ctx, `UPDATE attempt_questions
SET status = $2, selected_option_ids = $3, answered_at = $4, last_seq = $5 WHERE id = $1`,
		id, status, selected, answered, seq)
	return err
}

// SetFlag — отметка «вернуться позже».
func SetFlag(ctx context.Context, q db.DBTX, id int64, flagged bool) error {
	_, err := q.Exec(ctx, `UPDATE attempt_questions SET flagged = $2 WHERE id = $1`, id, flagged)
	return err
}

// ScoringItem — что нужно для балла за вопрос.
type ScoringItem struct {
	ID       int64
	Weight   int64 // в сотых долях
	Correct  []int64
	Selected []int64
}

// ScoringItems — вопросы попытки с правильными вариантами.
func ScoringItems(ctx context.Context, q db.DBTX, attemptID int64) ([]ScoringItem, error) {
	rows, err := q.Query(ctx, `SELECT aq.id, (q.weight * 100)::bigint,
       ARRAY(SELECT o.id FROM answer_options o WHERE o.question_id = q.id AND o.is_correct),
       aq.selected_option_ids
FROM attempt_questions aq JOIN questions q ON q.id = aq.question_id
WHERE aq.attempt_id = $1 ORDER BY aq.position`, attemptID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ScoringItem])
}

// AttemptTotals — итог, записываемый при завершении; баллы и процент — в сотых долях.
type AttemptTotals struct {
	FinishedAt time.Time
	Reason     string
	Score      int64
	Max        int64
	Percent    int64
	Passed     bool
}

// FinishAttempt записывает баллы за вопросы и закрывает попытку одним условным UPDATE
// (FR-AC-6); false — она уже закрыта.
func FinishAttempt(ctx context.Context, tx pgx.Tx, id int64, t AttemptTotals, questionIDs, scores []int64) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE attempts SET status = 'finished', finished_at = $2, finish_reason = $3,
    score = $4::numeric / 100, max_score = $5::numeric / 100, percent = $6::numeric / 100, passed = $7
WHERE id = $1 AND status = 'in_progress'`, id, t.FinishedAt, t.Reason, t.Score, t.Max, t.Percent, t.Passed)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE attempt_questions aq SET score = s.score::numeric / 100
FROM unnest($1::bigint[], $2::bigint[]) AS s(id, score) WHERE aq.id = s.id`, questionIDs, scores)
	return true, err
}

// Event — запись журнала попытки (FR-AC-9): только добавление.
type Event struct {
	AttemptID  int64
	QuestionID *int64 // attempt_questions.id
	Type       string
	Payload    map[string]any
	Seq        *int
	At         time.Time
	IP         *netip.Addr
	UserAgent  string
	SessionID  *int64
}

// WriteEvent добавляет событие в журнал.
func WriteEvent(ctx context.Context, q db.DBTX, e Event) error {
	if e.Payload == nil {
		e.Payload = map[string]any{}
	}
	var ua *string
	if e.UserAgent != "" {
		ua = &e.UserAgent
	}
	_, err := q.Exec(ctx, `INSERT INTO attempt_events
    (attempt_id, attempt_question_id, type, payload, seq, created_at, ip, user_agent, session_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.AttemptID, e.QuestionID, e.Type, e.Payload, e.Seq, e.At, e.IP, ua, e.SessionID)
	return err
}

// QuestionType — одиночный или множественный выбор.
func QuestionType(ctx context.Context, q db.DBTX, id int64) (string, error) {
	var t string
	err := q.QueryRow(ctx, `SELECT type FROM questions WHERE id = $1`, id).Scan(&t)
	return t, err
}

// QuestionImage — картинка вопроса: номер в вопросе и размеры.
type QuestionImage struct {
	N      int
	Width  int
	Height int
}

// QuestionContentIn — вопрос на одном языке: без ID из банка и без признаков правильности
// наружу их отдаёт только разбор после попытки.
type QuestionContentIn struct {
	Type        string
	Text        string
	Explanation *string // на языке lang, а без него — на другом (FR-LANG-6)
	Options     map[int64]OptionIn
	Images      []QuestionImage
}

// OptionIn — вариант на языке попытки.
type OptionIn struct {
	Text    string
	Correct bool
}

// QuestionsIn — содержимое вопросов на языке lang.
func QuestionsIn(ctx context.Context, q db.DBTX, ids []int64, lang string) (map[int64]*QuestionContentIn, error) {
	out := map[int64]*QuestionContentIn{}
	rows, err := q.Query(ctx, `SELECT id, type,
       coalesce(CASE $2::text WHEN 'ru' THEN text ELSE text_kk END, text, text_kk),
       CASE $2::text WHEN 'ru' THEN coalesce(explanation, explanation_kk) ELSE coalesce(explanation_kk, explanation) END
FROM questions WHERE id = ANY($1)`, ids, lang)
	if err != nil {
		return nil, err
	}
	var (
		id int64
		c  QuestionContentIn
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &c.Type, &c.Text, &c.Explanation}, func() error {
		x := c
		x.Options = map[int64]OptionIn{}
		out[id] = &x
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT question_id, id,
       coalesce(CASE $2::text WHEN 'ru' THEN text ELSE text_kk END, text, text_kk), is_correct
FROM answer_options WHERE question_id = ANY($1)`, ids, lang)
	if err != nil {
		return nil, err
	}
	var (
		option int64
		o      OptionIn
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &option, &o.Text, &o.Correct}, func() error {
		out[id].Options[option] = o
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT qi.question_id,
       row_number() OVER (PARTITION BY qi.question_id ORDER BY qi.position)::int, i.width, i.height
FROM question_images qi JOIN images i ON i.id = qi.image_id
WHERE qi.question_id = ANY($1) ORDER BY qi.question_id, qi.position`, ids)
	if err != nil {
		return nil, err
	}
	var img QuestionImage
	_, err = pgx.ForEachRow(rows, []any{&id, &img.N, &img.Width, &img.Height}, func() error {
		out[id].Images = append(out[id].Images, img)
		return nil
	})
	return out, err
}

// IssuedImage — картинка номер n выданного вопроса своей идущей попытки (FR-AC-8): всё
// проверяется одним запросом, ID картинки наружу не нужен.
func IssuedImage(ctx context.Context, q db.DBTX, attemptID, userID, linkID int64, position, n int) (imageID int64, mime string, deadline time.Time, err error) {
	err = q.QueryRow(ctx, `SELECT i.id, i.mime, t.deadline_at
FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
JOIN examinees e ON e.id = a.examinee_id
JOIN attempt_questions aq ON aq.attempt_id = t.id AND aq.position = $4 AND aq.status <> 'not_issued'
JOIN LATERAL (SELECT image_id FROM question_images WHERE question_id = aq.question_id
              ORDER BY position OFFSET $5 - 1 LIMIT 1) qi ON true
JOIN images i ON i.id = qi.image_id
WHERE t.id = $1 AND e.user_id = $2 AND ($3 = 0 OR t.access_link_id = $3) AND t.status = 'in_progress'`,
		attemptID, userID, linkID, position, n).Scan(&imageID, &mime, &deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return imageID, mime, deadline, err
}
