package repo

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// TestFields — то, что задаёт автор тестирования (FR-T-1).
type TestFields struct {
	Name              *string // название — на любом из языков или обоих
	NameKK            *string
	Description       *string // инструкция перед стартом, необязательна
	DescriptionKK     *string
	LangRU            bool // языки прохождения (FR-T-16)
	LangKK            bool
	SoftwareVersionID *int64
	TimeLimitSec      *int
	PassMode          string // percent | points
	PassScore         float64
	MaxAttempts       int
	ShuffleQuestions  bool
	ShuffleOptions    bool
	ResultVisibility  string
	IssueCertificate  bool
	Source            string // rules — по темам, list — набор конкретных вопросов (FR-T-9)
	ListCount         *int   // сколько случайных вопросов набора выдаётся; только для list
}

// TestRule — правило отбора «тема → N вопросов» (FR-T-2). Поля темы заполняются при чтении.
type TestRule struct {
	TopicID          int64
	IncludeSubtopics bool
	QuestionCount    int

	TopicName     string
	TopicNameKK   *string
	OwnerClientID *int64
	TopicActive   bool // ни тема, ни темы выше не в архиве (решение 72)
}

// Test — тестирование проекта.
type Test struct {
	ID            int64
	ProjectID     int64
	ProjectName   string
	ProjectActive bool
	ClientID      int64
	ClientName    string
	TestFields
	SoftwareID        *int64
	SoftwareShortName *string
	Version           *VersionRef
	Status            string
	FirstAssignedAt   *time.Time // после него тестирование не меняется (FR-T-14)
	QuestionCount     int        // сколько вопросов получает тестируемый
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

const testSelect = `SELECT x.id, x.project_id, p.name, p.is_active, x.client_id, cl.name,
       x.name, x.name_kk, x.description, x.description_kk, x.lang_ru, x.lang_kk, x.software_version_id,
       x.time_limit_sec, x.pass_mode, x.pass_score, x.max_attempts, x.shuffle_questions, x.shuffle_options,
       x.result_visibility, x.issue_certificate, v.software_id, s.short_name, v.major, v.minor, v.release,
       x.status, x.first_assigned_at,
       coalesce(x.list_count, (SELECT coalesce(sum(r.question_count), 0) FROM test_rules r WHERE r.test_id = x.id)),
       x.created_at, x.updated_at, x.question_source, x.list_count`

const testFrom = `
FROM tests x
JOIN projects p ON p.id = x.project_id
JOIN clients cl ON cl.id = x.client_id
LEFT JOIN software_versions v ON v.id = x.software_version_id
LEFT JOIN software s ON s.id = v.software_id`

func scanTest(row pgx.Row) (Test, error) {
	var (
		t       Test
		version [3]*int
	)
	err := row.Scan(&t.ID, &t.ProjectID, &t.ProjectName, &t.ProjectActive, &t.ClientID, &t.ClientName,
		&t.Name, &t.NameKK, &t.Description, &t.DescriptionKK, &t.LangRU, &t.LangKK, &t.SoftwareVersionID,
		&t.TimeLimitSec, &t.PassMode, &t.PassScore, &t.MaxAttempts, &t.ShuffleQuestions, &t.ShuffleOptions,
		&t.ResultVisibility, &t.IssueCertificate, &t.SoftwareID, &t.SoftwareShortName, &version[0], &version[1], &version[2],
		&t.Status, &t.FirstAssignedAt, &t.QuestionCount, &t.CreatedAt, &t.UpdatedAt, &t.Source, &t.ListCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if version[0] != nil && version[1] != nil && version[2] != nil {
		t.Version = &VersionRef{Major: *version[0], Minor: *version[1], Release: *version[2]}
	}
	return t, err
}

// GetTest — тестирование по ID без правил.
func GetTest(ctx context.Context, q db.DBTX, id int64) (Test, error) {
	return scanTest(q.QueryRow(ctx, testSelect+testFrom+` WHERE x.id = $1`, id))
}

// LockTest блокирует тестирование до конца транзакции: правка не пересечётся с назначением.
func LockTest(ctx context.Context, q db.DBTX, id int64) error {
	var found int64
	err := q.QueryRow(ctx, `SELECT id FROM tests WHERE id = $1 FOR UPDATE`, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// TestSorts — допустимые поля сортировки списка тестирований (NFR-P-5).
var TestSorts = map[string]string{
	"name":       "lower(coalesce(x.name, x.name_kk))",
	"created_at": "x.created_at",
	"updated_at": "x.updated_at",
}

// TestFilter — фильтр списка тестирований.
type TestFilter struct {
	ProjectID int64  // 0 — все проекты в области видимости
	ClientID  int64  // 0 — все клиенты в области видимости
	Query     string // подстрока названия на любом языке
	Status    string
	All       bool // без ограничения по клиентам; иначе только IDs (FR-ROLE-2)
	IDs       []int64
	Sort      Sort
	Page      Page
}

// ListTests — страница тестирований и общее число подходящих.
func ListTests(ctx context.Context, q db.DBTX, f TestFilter) ([]Test, int, error) {
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if !f.All {
		where = append(where, "x.client_id = ANY("+arg(f.IDs)+")")
	}
	if f.ProjectID != 0 {
		where = append(where, "x.project_id = "+arg(f.ProjectID))
	}
	if f.ClientID != 0 {
		where = append(where, "x.client_id = "+arg(f.ClientID))
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(x.name ILIKE "+p+" OR x.name_kk ILIKE "+p+")")
	}
	switch f.Status {
	case "":
	case "current": // всё, кроме архива (FR-ARC-1)
		where = append(where, "x.status <> 'archived'")
	default:
		where = append(where, "x.status = "+arg(f.Status))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM tests x`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := testSelect + testFrom + cond + ` ORDER BY ` + f.Sort.SQL(TestSorts, "name") + `, x.id LIMIT ` +
		arg(f.Page.Limit) + ` OFFSET ` + arg(f.Page.Offset)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Test, error) { return scanTest(r) })
	return list, total, err
}

// testArgs — значения полей в порядке колонок CreateTest и UpdateTest.
func testArgs(f TestFields) []any {
	return []any{
		f.Name, f.NameKK, f.Description, f.DescriptionKK, f.LangRU, f.LangKK, f.SoftwareVersionID, f.TimeLimitSec,
		f.PassMode, f.PassScore, f.MaxAttempts, f.ShuffleQuestions, f.ShuffleOptions, f.ResultVisibility, f.IssueCertificate,
		f.Source, f.ListCount,
	}
}

// CreateTest добавляет черновик тестирования проекта и возвращает его ID.
func CreateTest(ctx context.Context, q db.DBTX, projectID, clientID int64, f TestFields, by int64) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO tests (name, name_kk, description, description_kk, lang_ru, lang_kk,
    software_version_id, time_limit_sec, pass_mode, pass_score, max_attempts, shuffle_questions, shuffle_options,
    result_visibility, issue_certificate, question_source, list_count, project_id, client_id, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20) RETURNING id`,
		append(testArgs(f), projectID, clientID, by)...).Scan(&id)
	return id, err
}

// UpdateTest меняет тестирование, которое ещё не назначалось (FR-T-14); false — уже назначалось.
func UpdateTest(ctx context.Context, q db.DBTX, id int64, f TestFields, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE tests SET name = $1, name_kk = $2, description = $3, description_kk = $4,
    lang_ru = $5, lang_kk = $6, software_version_id = $7, time_limit_sec = $8, pass_mode = $9, pass_score = $10,
    max_attempts = $11, shuffle_questions = $12, shuffle_options = $13, result_visibility = $14,
    issue_certificate = $15, question_source = $16, list_count = $17, updated_at = $18
WHERE id = $19 AND first_assigned_at IS NULL`, append(testArgs(f), now, id)...)
	return err == nil && tag.RowsAffected() == 1, err
}

// topicActive — выражение «ни тема t0, ни темы выше не в архиве» (решение 72).
func topicActive(t0 string) string {
	return `NOT EXISTS (
    WITH RECURSIVE up AS (
        SELECT id, parent_id, is_active FROM topics WHERE id = ` + t0 + `
        UNION ALL SELECT t.id, t.parent_id, t.is_active FROM topics t JOIN up ON t.id = up.parent_id)
    SELECT 1 FROM up WHERE NOT up.is_active)`
}

// TestRules — правила тестирования по порядку.
func TestRules(ctx context.Context, q db.DBTX, testID int64) ([]TestRule, error) {
	rows, err := q.Query(ctx, `SELECT r.topic_id, r.include_subtopics, r.question_count, t.name, t.name_kk,
       t.owner_client_id, `+topicActive("r.topic_id")+`
FROM test_rules r JOIN topics t ON t.id = r.topic_id
WHERE r.test_id = $1 ORDER BY r.position, r.id`, testID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TestRule])
}

// ReplaceTestRules заменяет правила тестирования; владелец правила берётся у темы, а допустим
// ли он, проверяет и база (test_rules_owner_allowed_ck, FR-OWN-2).
func ReplaceTestRules(ctx context.Context, q db.DBTX, testID, clientID int64, rules []TestRule) error {
	if _, err := q.Exec(ctx, `DELETE FROM test_rules WHERE test_id = $1`, testID); err != nil {
		return err
	}
	for i, r := range rules {
		if _, err := q.Exec(ctx, `INSERT INTO test_rules
    (test_id, client_id, topic_id, owner_key, include_subtopics, question_count, position)
SELECT $1, $2, t.id, t.owner_key, $4, $5, $6 FROM topics t WHERE t.id = $3`,
			testID, clientID, r.TopicID, r.IncludeSubtopics, r.QuestionCount, i+1); err != nil {
			return err
		}
	}
	return nil
}

// PoolCounts — сколько подходящих вопросов есть на каждом языке.
type PoolCounts struct {
	RU int
	KK int
}

// Pool — подходящие вопросы по каждому правилу и во всех правилах вместе без повторов.
type Pool struct {
	Rules []PoolCounts // в порядке переданных правил
	Total PoolCounts
}

// candidates — вопросы, подходящие каждому правилу (FR-T-2, DB_SCHEMA.md, разд. 5):
// активные, из неархивной ветки тем, библиотеки или клиента $3 (FR-OWN-2), не отключённые
// для него (FR-Q-10) и применимые к версии ПО $4 (FR-T-15).
var candidates = `WITH RECURSIVE rules AS (
    SELECT * FROM unnest($1::bigint[], $2::boolean[]) WITH ORDINALITY AS r(topic_id, subtopics, idx)
), rule_topics AS (
    SELECT r.idx, r.topic_id, r.subtopics FROM rules r WHERE ` + topicActive("r.topic_id") + `
    UNION ALL
    SELECT rt.idx, t.id, rt.subtopics FROM rule_topics rt
    JOIN topics t ON t.parent_id = rt.topic_id AND t.is_active
    WHERE rt.subtopics
), candidates AS (
    SELECT rt.idx, q.id, q.text IS NOT NULL AS ru, q.text_kk IS NOT NULL AS kk
    FROM rule_topics rt
    JOIN questions q ON q.topic_id = rt.topic_id AND q.is_active
    LEFT JOIN software_versions vf ON vf.id = q.version_from_id
    LEFT JOIN software_versions vt ON vt.id = q.version_to_id
    WHERE (q.owner_client_id IS NULL OR q.owner_client_id = $3)
      AND NOT EXISTS (SELECT 1 FROM client_question_exclusions e WHERE e.client_id = $3 AND e.question_id = q.id)
      AND NOT (q.id = ANY(coalesce($5::bigint[], '{}')))
      AND ($4::bigint IS NULL OR q.software_id IS NULL OR EXISTS (
          SELECT 1 FROM software_versions tv
          WHERE tv.id = $4 AND tv.software_id = q.software_id
            AND vf.sort_key <= tv.sort_key AND (vt.id IS NULL OR vt.sort_key >= tv.sort_key)))
)`

// CountPool считает подходящие вопросы по правилам тестирования клиента (FR-T-4, FR-T-16);
// without — вопросы, которые считать отсутствующими (что будет после их отключения, FR-Q-10).
func CountPool(ctx context.Context, q db.DBTX, clientID int64, versionID *int64, rules []TestRule, without ...int64) (Pool, error) {
	topics := make([]int64, len(rules))
	subtopics := make([]bool, len(rules))
	for i, r := range rules {
		topics[i], subtopics[i] = r.TopicID, r.IncludeSubtopics
	}
	pool := Pool{Rules: make([]PoolCounts, len(rules))}
	rows, err := q.Query(ctx, candidates+`
SELECT idx, count(DISTINCT id) FILTER (WHERE ru), count(DISTINCT id) FILTER (WHERE kk)
FROM candidates GROUP BY GROUPING SETS ((idx), ())`, topics, subtopics, clientID, versionID, without)
	if err != nil {
		return pool, err
	}
	var (
		idx    *int64 // nil — итог по всем правилам
		counts PoolCounts
	)
	_, err = pgx.ForEachRow(rows, []any{&idx, &counts.RU, &counts.KK}, func() error {
		if idx == nil {
			pool.Total = counts
		} else {
			pool.Rules[*idx-1] = counts
		}
		return nil
	})
	return pool, err
}

// SetTestStatus меняет статус тестирования (FR-T-12); допустимость перехода проверяет сервис.
// SetTestCertificates включает или выключает выдачу сертификатов — и у назначенного
// тестирования (решение 130).
func SetTestCertificates(ctx context.Context, q db.DBTX, id int64, on bool, now time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE tests SET issue_certificate = $2, updated_at = $3 WHERE id = $1`, id, on, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func SetTestStatus(ctx context.Context, q db.DBTX, id int64, status string, now time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE tests SET status = $2, updated_at = $3 WHERE id = $1`, id, status, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteTest удаляет ни разу не назначенное тестирование с правилами; false — уже назначалось.
func DeleteTest(ctx context.Context, q db.DBTX, id int64) (bool, error) {
	tag, err := q.Exec(ctx, `DELETE FROM tests WHERE id = $1 AND first_assigned_at IS NULL`, id)
	return err == nil && tag.RowsAffected() == 1, err
}
