package repo

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// ReportFilter — отбор назначений для отчётов (FR-RP-1, FR-RJ-1, FR-RJ-2, FR-CL-6). Период —
// по дате назначения: в отчёт попадают назначения, выданные в нём, со всеми их попытками
// (решение 116). Нули, пустые строки и nil не ограничивают.
type ReportFilter struct {
	ClientID      int64
	ProjectID     int64
	TestID        int64
	ExamineeID    int64
	From, To      *time.Time
	TrainingGroup string
	Department    string
	Status        string // статус назначения (FR-AS-5)
	Query         string // ФИО или логин
	All           bool   // без ограничения по клиентам; иначе только IDs (FR-ROLE-2)
	IDs           []int64
	Sort          Sort
	Page          Page
}

// reportWhere — условия по колонкам назначения a (таблица assignments или assignmentSelect)
// и сотрудника; arg добавляет параметр запроса.
func reportWhere(f ReportFilter, arg func(any) string, wrapped bool) []string {
	col := func(table, name string) string {
		if wrapped {
			return "a." + name
		}
		return table + "." + name
	}
	where := []string{"true"}
	if !f.All {
		where = append(where, col("a", "client_id")+" = ANY("+arg(f.IDs)+")")
	}
	for column, id := range map[string]int64{col("a", "client_id"): f.ClientID, col("x", "project_id"): f.ProjectID,
		col("a", "test_id"): f.TestID, col("a", "examinee_id"): f.ExamineeID} {
		if id != 0 {
			where = append(where, column+" = "+arg(id))
		}
	}
	if f.From != nil {
		where = append(where, col("a", "created_at")+" >= "+arg(*f.From))
	}
	if f.To != nil {
		where = append(where, col("a", "created_at")+" < "+arg(*f.To))
	}
	if f.TrainingGroup != "" {
		where = append(where, col("a", "training_group")+" = "+arg(f.TrainingGroup))
	}
	if f.Department != "" {
		// Без учёта регистра: подразделение вводят текстом.
		where = append(where, "lower(a.examinee_department) = lower("+arg(f.Department)+")")
	}
	return where
}

// AttemptBrief — итог действительной завершённой попытки: последней или лучшей.
type AttemptBrief struct {
	ID         int64
	Score      int64 // в сотых долях
	MaxScore   int64
	Percent    int64
	Passed     bool
	FinishedAt time.Time
	// Должность и подразделение на момент попытки (FR-CL-8) — для протокола (FR-RE-5).
	Position   *string
	Department *string
}

// ReportRow — строка таблицы тестируемых (FR-RJ-2): назначение с последним и лучшим
// результатом по действительным попыткам (FR-AN-3).
type ReportRow struct {
	Assignment
	Last, Best *AttemptBrief
	Annulled   int // аннулированных попыток
	// Действующий сертификат назначения (FR-RE-6); nil — нет.
	CertificateID     *int64
	CertificateNumber *string
}

// ReportRowSorts — поля сортировки таблицы тестируемых.
var ReportRowSorts = map[string]string{
	"full_name":  "lower(a.full_name)",
	"department": "lower(a.examinee_department)",
	"best":       "b.percent",
	"last":       "l.percent",
	"status":     "a.status",
}

const briefLateral = `SELECT t.id, (t.score * 100)::bigint AS score, (t.max_score * 100)::bigint AS max_score,
           (t.percent * 100)::bigint AS percent, t.passed, t.finished_at, t.examinee_position, t.examinee_department
    FROM attempts t WHERE t.assignment_id = a.id AND t.status = 'finished' AND t.annulled_at IS NULL`

// certificateLateral — действующий сертификат назначения (FR-RE-6): только в строках таблицы.
const certificateLateral = `
LEFT JOIN LATERAL (SELECT c.id, c.number FROM certificates c JOIN attempts t ON t.id = c.attempt_id
    WHERE t.assignment_id = a.id AND c.revoked_at IS NULL ORDER BY c.issued_at LIMIT 1) cert ON true`

// ReportRows — страница таблицы тестируемых и общее число. Отозванные назначения без
// попыток в отчёты не входят.
func ReportRows(ctx context.Context, q db.DBTX, now time.Time, f ReportFilter) ([]ReportRow, int, error) {
	args := []any{now}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := append(reportWhere(f, arg, true), "(a.revoked_at IS NULL OR a.used > 0)")
	if f.Status != "" {
		where = append(where, "a.status = "+arg(f.Status))
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(a.full_name ILIKE "+p+" OR a.login ILIKE "+p+")")
	}
	brief := `
LEFT JOIN LATERAL (` + briefLateral + ` ORDER BY t.finished_at DESC, t.id DESC LIMIT 1) l ON true
LEFT JOIN LATERAL (` + briefLateral + ` ORDER BY t.percent DESC, t.finished_at, t.id LIMIT 1) b ON true`
	from := ` FROM (` + assignmentSelect + `) a` + brief + ` WHERE ` + strings.Join(where, " AND ")

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := f.Sort.SQL(ReportRowSorts, "full_name")
	if f.Sort.Desc {
		order += " NULLS LAST"
	}
	rows, err := q.Query(ctx, `SELECT a.*, l.id, l.score, l.max_score, l.percent, l.passed, l.finished_at,
       l.examinee_position, l.examinee_department,
       b.id, b.score, b.max_score, b.percent, b.passed, b.finished_at, b.examinee_position, b.examinee_department,
       (SELECT count(*) FROM attempts t WHERE t.assignment_id = a.id AND t.annulled_at IS NOT NULL)::int,
       cert.id, cert.number`+
		strings.Replace(from, brief+` WHERE `, brief+certificateLateral+` WHERE `, 1)+` ORDER BY `+order+`, lower(a.full_name), a.id LIMIT `+arg(f.Page.Limit)+` OFFSET `+arg(f.Page.Offset), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, scanReportRow)
	return list, total, err
}

// briefScan — nullable-поля попытки для LEFT JOIN.
type briefScan struct {
	id, score, max, percent *int64
	passed                  *bool
	at                      *time.Time
	position, department    *string
}

func (b *briefScan) dest() []any {
	return []any{&b.id, &b.score, &b.max, &b.percent, &b.passed, &b.at, &b.position, &b.department}
}

func (b *briefScan) value() *AttemptBrief {
	if b.id == nil {
		return nil
	}
	return &AttemptBrief{ID: *b.id, Score: *b.score, MaxScore: *b.max, Percent: *b.percent, Passed: *b.passed, FinishedAt: *b.at,
		Position: b.position, Department: b.department}
}

func scanReportRow(row pgx.CollectableRow) (ReportRow, error) {
	var (
		r          ReportRow
		last, best briefScan
	)
	dest := append(assignmentDest(&r.Assignment), last.dest()...)
	dest = append(dest, best.dest()...)
	dest = append(dest, &r.Annulled, &r.CertificateID, &r.CertificateNumber)
	if err := row.Scan(dest...); err != nil {
		return r, err
	}
	r.Last, r.Best = last.value(), best.value()
	return r, nil
}

// StatsAssignment — назначение для сводки (FR-RJ-1): что с ним стало.
type StatsAssignment struct {
	TestID      int64
	TestName    *string
	TestNameKK  *string
	ProjectID   int64
	ProjectName string
	Started     bool // есть попытка
	Finished    bool // есть завершённая попытка
	Passed      bool // сдано действительной попыткой
	Annulled    int  // аннулированных попыток
}

// StatsScore — процент действительной завершённой попытки, в сотых долях.
type StatsScore struct {
	TestID  int64
	Percent int64
}

// MaxStatsAssignments — предел назначений в одной сводке: на проект их сотни, на клиента — тысячи.
const MaxStatsAssignments = 50_000

// Stats — назначения и проценты действительных попыток для сводки. Отозванные назначения
// без попыток не входят; аннулированные попытки в проценты не входят (FR-AN-3).
func Stats(ctx context.Context, q db.DBTX, f ReportFilter) ([]StatsAssignment, []StatsScore, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := strings.Join(reportWhere(f, arg, false), " AND ")
	rows, err := q.Query(ctx, `SELECT a.test_id, x.name, x.name_kk, x.project_id, p.name,
       count(t.id) > 0, coalesce(bool_or(t.status = 'finished'), false),
       coalesce(bool_or(t.passed AND t.annulled_at IS NULL), false),
       (count(t.id) FILTER (WHERE t.annulled_at IS NOT NULL))::int
FROM assignments a
JOIN tests x ON x.id = a.test_id
JOIN projects p ON p.id = x.project_id
LEFT JOIN attempts t ON t.assignment_id = a.id
WHERE `+where+`
GROUP BY a.id, x.id, p.id
HAVING a.revoked_at IS NULL OR count(t.id) > 0
LIMIT `+strconv.Itoa(MaxStatsAssignments), args...)
	if err != nil {
		return nil, nil, err
	}
	assignments, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StatsAssignment])
	if err != nil {
		return nil, nil, err
	}
	rows, err = q.Query(ctx, `SELECT a.test_id, (t.percent * 100)::bigint
FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
JOIN tests x ON x.id = a.test_id
WHERE t.status = 'finished' AND t.annulled_at IS NULL AND `+where, args...)
	if err != nil {
		return nil, nil, err
	}
	scores, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StatsScore])
	return assignments, scores, err
}

// MaxPersonalAssignments — предел назначений в персональном отчёте.
const MaxPersonalAssignments = 500

// PersonalAssignments — назначения сотрудника для персонального отчёта (FR-RP-1), новые сверху.
func PersonalAssignments(ctx context.Context, q db.DBTX, now time.Time, f ReportFilter) ([]Assignment, error) {
	args := []any{now}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := reportWhere(f, arg, true)
	rows, err := q.Query(ctx, `SELECT * FROM (`+assignmentSelect+`) a WHERE `+strings.Join(where, " AND ")+
		` ORDER BY a.created_at DESC, a.id DESC LIMIT `+strconv.Itoa(MaxPersonalAssignments), args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAssignment)
}

// AttemptRowsOf — попытки назначений по порядку.
func AttemptRowsOf(ctx context.Context, q db.DBTX, assignmentIDs []int64) ([]AttemptRow, error) {
	rows, err := q.Query(ctx, attemptRowSelect+` WHERE t.assignment_id = ANY($1) ORDER BY t.assignment_id, t.number`, assignmentIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAttemptRow)
}

// MyResult — попытка в своём отчёте тестируемого (FR-RP-4): итог — только по настройке
// тестирования (FR-T-10).
type MyResult struct {
	AttemptID    int64
	AssignmentID int64
	Name         *string
	NameKK       *string
	Number       int
	Status       string
	StartedAt    time.Time
	FinishedAt   *time.Time
	Visibility   string
	Score        *int64
	MaxScore     *int64
	Percent      *int64
	Passed       *bool
	Annulled     bool
	// Действующий сертификат попытки (FR-RE-6); nil — нет.
	CertificateID     *int64
	CertificateNumber *string
}

// MaxMyResults — сколько своих попыток показывается тестируемому.
const MaxMyResults = 500

// MyResults — свои попытки, новые сверху. Сессия по ссылке видит только попытку этой ссылки.
func MyResults(ctx context.Context, q db.DBTX, userID, onlyAssignment, linkID int64) ([]MyResult, error) {
	rows, err := q.Query(ctx, `SELECT t.id, a.id, x.name, x.name_kk, t.number, t.status, t.started_at, t.finished_at,
       x.result_visibility, (t.score * 100)::bigint, (t.max_score * 100)::bigint, (t.percent * 100)::bigint, t.passed,
       t.annulled_at IS NOT NULL, c.id, c.number
FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
JOIN examinees e ON e.id = a.examinee_id
JOIN tests x ON x.id = a.test_id
LEFT JOIN certificates c ON c.attempt_id = t.id AND c.revoked_at IS NULL
WHERE e.user_id = $1 AND a.revoked_at IS NULL AND ($2 = 0 OR a.id = $2) AND ($3 = 0 OR t.access_link_id = $3)
ORDER BY t.started_at DESC, t.id DESC LIMIT `+strconv.Itoa(MaxMyResults), userID, onlyAssignment, linkID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MyResult])
}

// QuestionStat — аналитика вопроса тестирования (FR-RJ-5): по действительным завершённым
// попыткам, в которых вопрос был выдан (решение 117).
type QuestionStat struct {
	QuestionID int64
	Type       string
	Text       *string
	TextKK     *string
	Weight     int64 // в сотых долях
	Issued     int   // выдан
	Answered   int   // дан ответ (остальные — пропущены или без ответа)
	Correct    int   // полный балл
	Partial    int   // часть балла (множественный выбор)
	ScoreSum   int64 // сумма баллов, в сотых долях
	Options    []OptionStat
}

// OptionStat — вариант ответа и сколько раз его выбрали.
type OptionStat struct {
	ID      int64
	Text    *string
	TextKK  *string
	Correct bool
	Chosen  int
}

// MaxQuestionStats — предел вопросов в аналитике: у тестирования их сотни.
const MaxQuestionStats = 2000

// QuestionStats — аналитика вопросов по назначениям отбора (обычно — одного тестирования).
// Аннулированные и незавершённые попытки не учитываются (FR-AN-3).
func QuestionStats(ctx context.Context, q db.DBTX, f ReportFilter) ([]QuestionStat, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	joins := `FROM attempt_questions aq
JOIN attempts t ON t.id = aq.attempt_id
JOIN assignments a ON a.id = t.assignment_id
JOIN tests x ON x.id = a.test_id
`
	where := ` WHERE t.status = 'finished' AND t.annulled_at IS NULL AND aq.status <> 'not_issued' AND ` +
		strings.Join(reportWhere(f, arg, false), " AND ")
	rows, err := q.Query(ctx, `SELECT aq.question_id, qq.type, qq.text, qq.text_kk, (qq.weight * 100)::bigint,
       count(*)::int, (count(*) FILTER (WHERE aq.status = 'answered'))::int,
       (count(*) FILTER (WHERE aq.score >= qq.weight))::int,
       (count(*) FILTER (WHERE aq.score > 0 AND aq.score < qq.weight))::int,
       (coalesce(sum(aq.score), 0) * 100)::bigint
`+joins+`JOIN questions qq ON qq.id = aq.question_id`+where+`
GROUP BY aq.question_id, qq.id
ORDER BY aq.question_id LIMIT `+strconv.Itoa(MaxQuestionStats), args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (QuestionStat, error) {
		var s QuestionStat
		err := r.Scan(&s.QuestionID, &s.Type, &s.Text, &s.TextKK, &s.Weight, &s.Issued, &s.Answered, &s.Correct,
			&s.Partial, &s.ScoreSum)
		return s, err
	})
	if err != nil || len(list) == 0 {
		return list, err
	}

	ids := make([]int64, len(list))
	byID := make(map[int64]*QuestionStat, len(list))
	for i := range list {
		ids[i] = list[i].QuestionID
		byID[list[i].QuestionID] = &list[i]
	}
	chosen := map[int64]int{}
	rows, err = q.Query(ctx, `SELECT s.id, count(*)::int `+joins+`CROSS JOIN LATERAL unnest(aq.selected_option_ids) s(id)`+
		where+` AND aq.question_id = ANY(`+arg(ids)+`) GROUP BY s.id`, args...)
	if err != nil {
		return nil, err
	}
	var (
		id int64
		n  int
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error {
		chosen[id] = n
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT question_id, id, text, text_kk, is_correct FROM answer_options
WHERE question_id = ANY($1) ORDER BY question_id, position`, ids)
	if err != nil {
		return nil, err
	}
	var (
		question int64
		o        OptionStat
	)
	if _, err := pgx.ForEachRow(rows, []any{&question, &o.ID, &o.Text, &o.TextKK, &o.Correct}, func() error {
		o.Chosen = chosen[o.ID]
		s := byID[question]
		s.Options = append(s.Options, o)
		return nil
	}); err != nil {
		return nil, err
	}
	return list, nil
}
