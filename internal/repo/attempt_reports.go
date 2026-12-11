package repo

import (
	"context"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// AttemptRow — попытка в списке и шапке детализации для сотрудников (FR-R-1, FR-RP-3).
type AttemptRow struct {
	ID           int64
	AssignmentID int64
	Number       int
	Status       string
	Lang         string
	StartedAt    time.Time
	DeadlineAt   time.Time
	FinishedAt   *time.Time
	FinishReason *string
	// Итог в сотых долях; nil — попытка идёт.
	Score    *int64
	MaxScore *int64
	Percent  *int64
	Passed   *bool
	// Аннулирование (FR-AN-4): кто, когда и почему.
	AnnulledAt     *time.Time
	AnnulledByName *string
	AnnulReason    *string
	ExamineeID     int64
	FullName       string
	Login          string
	// Должность и подразделение на момент попытки (FR-CL-8).
	Position      *string
	Department    *string
	ClientID      int64
	ClientName    string
	ProjectID     int64
	ProjectName   string
	TestID        int64
	TestName      *string
	TestNameKK    *string
	PassMode      string
	PassScore     int64 // в сотых долях
	TrainingGroup *string
}

const attemptRowSelect = `SELECT t.id, t.assignment_id, t.number, t.status, t.lang, t.started_at, t.deadline_at,
       t.finished_at, t.finish_reason, (t.score * 100)::bigint, (t.max_score * 100)::bigint,
       (t.percent * 100)::bigint, t.passed, t.annulled_at, ub.full_name, t.annul_reason,
       a.examinee_id, e.full_name, u.login, t.examinee_position, t.examinee_department,
       a.client_id, cl.name, x.project_id, p.name, a.test_id, x.name, x.name_kk, x.pass_mode,
       (x.pass_score * 100)::bigint, a.training_group
FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
JOIN tests x ON x.id = a.test_id
JOIN projects p ON p.id = x.project_id
JOIN clients cl ON cl.id = a.client_id
JOIN examinees e ON e.id = a.examinee_id
JOIN users u ON u.id = e.user_id
LEFT JOIN users ub ON ub.id = t.annulled_by`

// dest — куда читать колонки attemptRowSelect.
func (a *AttemptRow) dest() []any {
	return []any{&a.ID, &a.AssignmentID, &a.Number, &a.Status, &a.Lang, &a.StartedAt, &a.DeadlineAt,
		&a.FinishedAt, &a.FinishReason, &a.Score, &a.MaxScore, &a.Percent, &a.Passed, &a.AnnulledAt,
		&a.AnnulledByName, &a.AnnulReason, &a.ExamineeID, &a.FullName, &a.Login, &a.Position, &a.Department,
		&a.ClientID, &a.ClientName, &a.ProjectID, &a.ProjectName, &a.TestID, &a.TestName, &a.TestNameKK,
		&a.PassMode, &a.PassScore, &a.TrainingGroup}
}

func scanAttemptRow(row pgx.CollectableRow) (AttemptRow, error) {
	var a AttemptRow
	err := row.Scan(a.dest()...)
	return a, err
}

// AttemptSorts — поля сортировки списка попыток (NFR-P-5).
var AttemptSorts = map[string]string{
	"started_at":  "t.started_at",
	"finished_at": "t.finished_at",
	"full_name":   "lower(e.full_name)",
	"percent":     "t.percent",
}

// AttemptStatuses — статусы попытки.
var AttemptStatuses = []string{"in_progress", "finished"}

// AttemptFilter — фильтр списка попыток (FR-R-1); нули, пустые строки и nil не ограничивают.
type AttemptFilter struct {
	ClientID      int64
	ProjectID     int64
	TestID        int64
	AssignmentID  int64
	ExamineeID    int64
	TrainingGroup string
	Query         string // ФИО или логин
	From, To      *time.Time
	Status        string
	Passed        *bool
	Annulled      *bool
	All           bool // без ограничения по клиентам; иначе только IDs (FR-ROLE-2)
	IDs           []int64
	Sort          Sort
	Page          Page
}

// ListAttempts — страница попыток и общее число.
func ListAttempts(ctx context.Context, q db.DBTX, f AttemptFilter) ([]AttemptRow, int, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := []string{"true"}
	if !f.All {
		where = append(where, "a.client_id = ANY("+arg(f.IDs)+")")
	}
	for column, id := range map[string]int64{"a.client_id": f.ClientID, "x.project_id": f.ProjectID,
		"a.test_id": f.TestID, "t.assignment_id": f.AssignmentID, "a.examinee_id": f.ExamineeID} {
		if id != 0 {
			where = append(where, column+" = "+arg(id))
		}
	}
	if f.TrainingGroup != "" {
		where = append(where, "a.training_group = "+arg(f.TrainingGroup))
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(e.full_name ILIKE "+p+" OR u.login ILIKE "+p+")")
	}
	if f.From != nil {
		where = append(where, "t.started_at >= "+arg(*f.From))
	}
	if f.To != nil {
		where = append(where, "t.started_at < "+arg(*f.To))
	}
	if f.Status != "" {
		where = append(where, "t.status = "+arg(f.Status))
	}
	if f.Passed != nil {
		where = append(where, "t.passed = "+arg(*f.Passed))
	}
	if f.Annulled != nil {
		if *f.Annulled {
			where = append(where, "t.annulled_at IS NOT NULL")
		} else {
			where = append(where, "t.annulled_at IS NULL")
		}
	}
	from := ` WHERE ` + strings.Join(where, " AND ")

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
JOIN tests x ON x.id = a.test_id
JOIN examinees e ON e.id = a.examinee_id
JOIN users u ON u.id = e.user_id`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := f.Sort.SQL(AttemptSorts, "started_at")
	if f.Sort.Desc {
		order += " NULLS LAST"
	}
	rows, err := q.Query(ctx, attemptRowSelect+from+` ORDER BY `+order+`, t.id DESC LIMIT `+
		arg(f.Page.Limit)+` OFFSET `+arg(f.Page.Offset), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, scanAttemptRow)
	return list, total, err
}

// GetAttemptRow — попытка по ID.
func GetAttemptRow(ctx context.Context, q db.DBTX, id int64) (AttemptRow, error) {
	rows, err := q.Query(ctx, attemptRowSelect+` WHERE t.id = $1`, id)
	if err != nil {
		return AttemptRow{}, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, scanAttemptRow)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// ReviewQuestion — вопрос попытки для детализации (FR-RP-3): на обоих языках, с выбором
// тестируемого, баллами и признаками правильности. Только для сотрудников.
type ReviewQuestion struct {
	Position      int
	QuestionID    int64
	Status        string
	Flagged       bool
	IssuedAt      *time.Time
	AnsweredAt    *time.Time
	Score         *int64 // в сотых долях; nil — попытка не завершена
	Weight        int64  // в сотых долях
	Type          string
	Text          *string
	TextKK        *string
	Explanation   *string
	ExplanationKK *string
	ImageIDs      []int64
	Options       []ReviewOption // в порядке показа в попытке
}

// ReviewOption — вариант в порядке показа.
type ReviewOption struct {
	Key      string
	Text     *string
	TextKK   *string
	Correct  bool
	Selected bool
}

// ReviewQuestions — вопросы попытки по порядку выдачи.
func ReviewQuestions(ctx context.Context, q db.DBTX, attemptID int64) ([]ReviewQuestion, error) {
	rows, err := q.Query(ctx, `SELECT aq.position, aq.question_id, aq.status, aq.flagged, aq.issued_at,
       aq.answered_at, (aq.score * 100)::bigint, (qq.weight * 100)::bigint, qq.type, qq.text, qq.text_kk,
       qq.explanation, qq.explanation_kk,
       ARRAY(SELECT qi.image_id FROM question_images qi WHERE qi.question_id = qq.id ORDER BY qi.position),
       aq.option_order, aq.option_keys, coalesce(aq.selected_option_ids, '{}')
FROM attempt_questions aq JOIN questions qq ON qq.id = aq.question_id
WHERE aq.attempt_id = $1 ORDER BY aq.position`, attemptID)
	if err != nil {
		return nil, err
	}
	type orderOf struct {
		ids, selected []int64
		keys          []string
	}
	var (
		out    []ReviewQuestion
		orders []orderOf
	)
	for rows.Next() {
		var (
			r ReviewQuestion
			o orderOf
		)
		if err := rows.Scan(&r.Position, &r.QuestionID, &r.Status, &r.Flagged, &r.IssuedAt, &r.AnsweredAt,
			&r.Score, &r.Weight, &r.Type, &r.Text, &r.TextKK, &r.Explanation, &r.ExplanationKK, &r.ImageIDs,
			&o.ids, &o.keys, &o.selected); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	ids := make([]int64, len(out))
	for i, r := range out {
		ids[i] = r.QuestionID
	}
	type option struct {
		text, textKK *string
		correct      bool
	}
	options := map[int64]option{}
	rows, err = q.Query(ctx, `SELECT id, text, text_kk, is_correct FROM answer_options WHERE question_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	var (
		id int64
		o  option
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &o.text, &o.textKK, &o.correct}, func() error {
		options[id] = o
		return nil
	}); err != nil {
		return nil, err
	}
	for i := range out {
		ord := orders[i]
		for j, optionID := range ord.ids {
			x := options[optionID]
			selected := false
			for _, s := range ord.selected {
				selected = selected || s == optionID
			}
			out[i].Options = append(out[i].Options, ReviewOption{
				Key: ord.keys[j], Text: x.text, TextKK: x.textKK, Correct: x.correct, Selected: selected,
			})
		}
	}
	return out, nil
}

// AttemptEventRow — событие журнала попытки (FR-AC-9).
type AttemptEventRow struct {
	ID        int64
	Type      string
	Position  *int
	Payload   map[string]any
	Seq       *int
	At        time.Time
	IP        *string
	UserAgent *string
	SessionID *int64
}

// MaxAttemptEvents — сколько событий попытки отдаётся за раз: на попытку их обычно десятки.
const MaxAttemptEvents = 5000

// AttemptEvents — журнал попытки по времени.
func AttemptEvents(ctx context.Context, q db.DBTX, attemptID int64) ([]AttemptEventRow, error) {
	rows, err := q.Query(ctx, `SELECT ev.id, ev.type, aq.position, ev.payload, ev.seq, ev.created_at,
       host(ev.ip), ev.user_agent, ev.session_id
FROM attempt_events ev LEFT JOIN attempt_questions aq ON aq.id = ev.attempt_question_id
WHERE ev.attempt_id = $1 ORDER BY ev.created_at, ev.id LIMIT `+strconv.Itoa(MaxAttemptEvents), attemptID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AttemptEventRow])
}

// ReportAccess — запись журнала просмотров и выгрузок отчётов (FR-RA-3).
type ReportAccess struct {
	UserID int64
	Report string // attempts, attempt, attempt_events…
	Params map[string]any
	Format string // screen | pdf | xlsx
	IP     *netip.Addr
	At     time.Time
}

// LogReportAccess добавляет запись в журнал просмотров (только добавление).
func LogReportAccess(ctx context.Context, q db.DBTX, r ReportAccess) error {
	if r.Params == nil {
		r.Params = map[string]any{}
	}
	_, err := q.Exec(ctx, `INSERT INTO report_access_log (user_id, report_type, params, format, ip, created_at)
VALUES ($1, $2, $3, $4, $5, $6)`, r.UserID, r.Report, r.Params, r.Format, r.IP, r.At)
	return err
}
