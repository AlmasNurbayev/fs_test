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

// Assignment — назначение тестирования одному сотруднику (FR-AS-1, FR-AS-2).
type Assignment struct {
	ID           int64
	TestID       int64
	TestName     *string
	TestNameKK   *string
	TestStatus   string
	ProjectID    int64
	ProjectName  string
	ClientID     int64
	ClientName   string
	ExamineeID   int64
	FullName     string
	Login        string
	AccessActive bool // вход сотрудника не заблокирован
	// Должность и подразделение на момент назначения (FR-AS-1).
	Position      *string
	Department    *string
	StartsAt      *time.Time
	EndsAt        time.Time
	TimeZone      string
	AccessMethod  string // password | link
	MaxAttempts   int
	ExtraAttempts int
	UsedAttempts  int
	InProgress    bool
	TrainingGroup *string
	Comment       *string
	RevokedAt     *time.Time
	CreatedAt     time.Time
	Status        string // вычисляется по попыткам, сроку и отзыву (FR-AS-5)
	ProjectActive bool
	// Действующая ссылка: не отозвана и не использована завершённой попыткой.
	LinkID    *int64
	LinkToken *string
	// Есть другое действующее назначение этого тестирования тому же сотруднику (решение 92).
	AssignedAgain bool
	// Вопросов на каком-то языке тестирования уже не хватает, начать нельзя (FR-T-4).
	// Заполняет сервис при показе списка.
	QuestionsShort bool
}

// AttemptsLeft — сколько попыток ещё можно начать.
func (a Assignment) AttemptsLeft() int { return max(a.MaxAttempts+a.ExtraAttempts-a.UsedAttempts, 0) }

// assignmentSelect — назначение со статусом; $1 — текущее время сервера.
const assignmentSelect = `SELECT a.id, a.test_id, x.name AS test_name, x.name_kk AS test_name_kk, x.status AS test_status,
       x.project_id, p.name AS project_name, a.client_id, cl.name AS client_name, a.examinee_id, e.full_name, u.login,
       e.is_active AS access_active, a.examinee_position, a.examinee_department, a.starts_at, a.ends_at, a.time_zone,
       a.access_method, a.max_attempts, a.extra_attempts, s.used, s.running > 0 AS in_progress, a.training_group,
       a.comment, a.revoked_at, a.created_at,
       CASE
           WHEN a.revoked_at IS NOT NULL THEN 'revoked'
           WHEN s.running > 0 THEN 'in_progress'
           WHEN s.valid > 0 THEN CASE WHEN s.passed > 0 THEN 'passed' ELSE 'failed' END
           WHEN s.finished > 0 THEN 'annulled'
           WHEN a.ends_at <= $1 THEN 'expired'
           ELSE 'not_started'
       END AS status,
       p.is_active AS project_active, link.id AS link_id, link.token AS link_token,
       EXISTS (SELECT 1 FROM assignments o WHERE o.test_id = a.test_id AND o.examinee_id = a.examinee_id
                   AND o.id <> a.id AND o.revoked_at IS NULL AND o.ends_at > $1) AS assigned_again
FROM assignments a
JOIN tests x ON x.id = a.test_id
JOIN projects p ON p.id = x.project_id
JOIN clients cl ON cl.id = a.client_id
JOIN examinees e ON e.id = a.examinee_id
JOIN users u ON u.id = e.user_id
CROSS JOIN LATERAL (
    SELECT count(*) AS used,
           count(*) FILTER (WHERE t.status = 'in_progress') AS running,
           count(*) FILTER (WHERE t.status = 'finished') AS finished,
           count(*) FILTER (WHERE t.status = 'finished' AND t.annulled_at IS NULL) AS valid,
           count(*) FILTER (WHERE t.passed AND t.annulled_at IS NULL) AS passed
    FROM attempts t WHERE t.assignment_id = a.id) s
LEFT JOIN LATERAL (
    SELECT l.id, l.token FROM access_links l
    LEFT JOIN attempts t ON t.access_link_id = l.id
    WHERE l.assignment_id = a.id AND l.revoked_at IS NULL AND (t.id IS NULL OR t.status = 'in_progress')
    ORDER BY l.id DESC LIMIT 1) link ON true`

func scanAssignment(row pgx.CollectableRow) (Assignment, error) {
	var a Assignment
	err := row.Scan(assignmentDest(&a)...)
	return a, err
}

// assignmentDest — куда читать колонки assignmentSelect по порядку.
func assignmentDest(a *Assignment) []any {
	return []any{&a.ID, &a.TestID, &a.TestName, &a.TestNameKK, &a.TestStatus, &a.ProjectID, &a.ProjectName,
		&a.ClientID, &a.ClientName, &a.ExamineeID, &a.FullName, &a.Login, &a.AccessActive, &a.Position, &a.Department,
		&a.StartsAt, &a.EndsAt, &a.TimeZone, &a.AccessMethod, &a.MaxAttempts, &a.ExtraAttempts, &a.UsedAttempts,
		&a.InProgress, &a.TrainingGroup, &a.Comment, &a.RevokedAt, &a.CreatedAt, &a.Status, &a.ProjectActive,
		&a.LinkID, &a.LinkToken, &a.AssignedAgain}
}

// AssignmentSorts — допустимые поля сортировки списка назначений (NFR-P-5).
var AssignmentSorts = map[string]string{
	"full_name":  "lower(full_name)",
	"ends_at":    "ends_at",
	"created_at": "created_at",
}

// AssignmentStatuses — статусы назначения (FR-AS-5).
var AssignmentStatuses = []string{"not_started", "in_progress", "passed", "failed", "annulled", "expired", "revoked"}

// AssignmentFilter — фильтр списка назначений; нули и пустые строки не ограничивают.
type AssignmentFilter struct {
	TestID        int64
	ProjectID     int64
	ClientID      int64
	Status        string
	TrainingGroup string
	Query         string // ФИО или логин
	All           bool   // без ограничения по клиентам; иначе только IDs (FR-ROLE-2)
	IDs           []int64
	Sort          Sort
	Page          Page
}

// ListAssignments — страница назначений и общее число.
func ListAssignments(ctx context.Context, q db.DBTX, now time.Time, f AssignmentFilter) ([]Assignment, int, error) {
	args := []any{now}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := []string{"true"}
	if !f.All {
		where = append(where, "client_id = ANY("+arg(f.IDs)+")")
	}
	for column, id := range map[string]int64{"test_id": f.TestID, "project_id": f.ProjectID, "client_id": f.ClientID} {
		if id != 0 {
			where = append(where, column+" = "+arg(id))
		}
	}
	if f.Status != "" {
		where = append(where, "status = "+arg(f.Status))
	}
	if f.TrainingGroup != "" {
		where = append(where, "training_group = "+arg(f.TrainingGroup))
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(full_name ILIKE "+p+" OR login ILIKE "+p+")")
	}
	from := ` FROM (` + assignmentSelect + `) a WHERE ` + strings.Join(where, " AND ")

	var total int
	// $1 участвует в подзапросе, поэтому передаётся и в подсчёт.
	if err := q.QueryRow(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `SELECT *`+from+` ORDER BY `+f.Sort.SQL(AssignmentSorts, "full_name")+`, id LIMIT `+
		arg(f.Page.Limit)+` OFFSET `+arg(f.Page.Offset), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, scanAssignment)
	return list, total, err
}

// AssignmentsByID — назначения по списку ID, в порядке ID.
func AssignmentsByID(ctx context.Context, q db.DBTX, now time.Time, ids []int64) ([]Assignment, error) {
	rows, err := q.Query(ctx, assignmentSelect+` WHERE a.id = ANY($2) ORDER BY a.id`, now, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAssignment)
}

// LockAssignmentTests блокирует тестирования назначений до конца транзакции. Все изменения
// назначений начинают с этой блокировки: она не даёт появиться второму действующему
// назначению и не пересекается с архивацией тестирования.
func LockAssignmentTests(ctx context.Context, q db.DBTX, ids []int64) error {
	_, err := q.Exec(ctx, `SELECT id FROM tests
		WHERE id IN (SELECT test_id FROM assignments WHERE id = ANY($1)) ORDER BY id FOR UPDATE`, ids)
	return err
}

// NewAssignment — то, что записывается при назначении.
type NewAssignment struct {
	TestID        int64
	ClientID      int64
	ExamineeID    int64
	StartsAt      *time.Time
	EndsAt        time.Time
	TimeZone      string
	AccessMethod  string
	MaxAttempts   int
	TrainingGroup *string
	Comment       *string
	CreatedBy     int64
	CreatedAt     time.Time
}

// InsertAssignment — назначение с должностью и подразделением сотрудника на этот момент.
func InsertAssignment(ctx context.Context, q db.DBTX, n NewAssignment) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO assignments (test_id, client_id, examinee_id, starts_at, ends_at, time_zone,
		    access_method, max_attempts, training_group, comment, created_by, created_at, examinee_position, examinee_department)
		SELECT $1::bigint, $2::bigint, e.id, $4::timestamptz, $5::timestamptz, $6::text, $7::text, $8::smallint, $9::text,
		       $10::text, $11::bigint, $12::timestamptz, e.position, e.department
		FROM examinees e WHERE e.id = $3 RETURNING id`,
		n.TestID, n.ClientID, n.ExamineeID, n.StartsAt, n.EndsAt, n.TimeZone, n.AccessMethod, n.MaxAttempts,
		n.TrainingGroup, n.Comment, n.CreatedBy, n.CreatedAt).Scan(&id)
	return id, err
}

// MarkTestAssigned — после первого назначения тестирование не меняется (FR-T-14).
func MarkTestAssigned(ctx context.Context, q db.DBTX, testID int64, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE tests SET first_assigned_at = $2, updated_at = $2 WHERE id = $1 AND first_assigned_at IS NULL`,
		testID, now)
	return err
}

// AssigneeState — сотрудник, которому назначают тестирование.
type AssigneeState struct {
	ID       int64
	ClientID int64
	FullName string
	IsActive bool
	Assigned bool // уже есть действующее назначение этого тестирования (решение 92)
}

// Assignees — выбранные сотрудники; строки блокируются от изменения до конца транзакции.
func Assignees(ctx context.Context, q db.DBTX, testID int64, ids []int64, now time.Time) ([]AssigneeState, error) {
	rows, err := q.Query(ctx, `SELECT e.id, e.client_id, e.full_name, e.is_active,
		    EXISTS (SELECT 1 FROM assignments a WHERE a.test_id = $1 AND a.examinee_id = e.id
		                AND a.revoked_at IS NULL AND a.ends_at > $3)
		FROM examinees e WHERE e.id = ANY($2) ORDER BY e.id FOR SHARE OF e`, testID, ids, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AssigneeState])
}

// Candidate — сотрудник в списке подбора (FR-AS-1).
type Candidate struct {
	ID          int64
	FullName    string
	Login       string
	PersonnelNo *string
	Position    *string
	Department  *string
	Assigned    bool
}

// Candidates — сотрудники клиента с разрешённым входом.
func Candidates(ctx context.Context, q db.DBTX, clientID, testID int64, now time.Time, limit int) ([]Candidate, error) {
	rows, err := q.Query(ctx, `SELECT e.id, e.full_name, u.login, e.personnel_no, e.position, e.department,
		    EXISTS (SELECT 1 FROM assignments a WHERE a.test_id = $2 AND a.examinee_id = e.id
		                AND a.revoked_at IS NULL AND a.ends_at > $3)
		FROM examinees e JOIN users u ON u.id = e.user_id
		WHERE e.client_id = $1 AND e.is_active ORDER BY lower(e.full_name), e.id LIMIT $4`, clientID, testID, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
}

// TrainingGroups — учебные группы, уже использованные в проекте (FR-AS-2).
func TrainingGroups(ctx context.Context, q db.DBTX, projectID int64) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT a.training_group FROM assignments a JOIN tests x ON x.id = a.test_id
		WHERE x.project_id = $1 AND a.training_group IS NOT NULL ORDER BY 1 LIMIT 200`, projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// TestTrainingGroups — учебные группы назначений тестирования у доступных клиентов: для отбора
// на вкладке «Результаты» и в протоколе (FR-RE-5, решение 129).
func TestTrainingGroups(ctx context.Context, q db.DBTX, testID int64, all bool, clientIDs []int64) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT a.training_group FROM assignments a
		WHERE a.test_id = $1 AND a.training_group IS NOT NULL AND ($2 OR a.client_id = ANY($3)) ORDER BY 1 LIMIT 500`,
		testID, all, clientIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// InsertAccessLink — новая одноразовая ссылка (FR-AS-4).
func InsertAccessLink(ctx context.Context, q db.DBTX, assignmentID int64, token string, hash []byte, userID int64, now time.Time) error {
	_, err := q.Exec(ctx, `INSERT INTO access_links (assignment_id, token_hash, token, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5)`, assignmentID, hash, token, userID, now)
	return err
}

// RevokeAccessLinks отзывает ссылки назначений, стирает их токены (решение 94) и завершает
// открытые по ним сессии (FR-AS-6).
func RevokeAccessLinks(ctx context.Context, q db.DBTX, assignmentIDs []int64, r Revocation) error {
	if _, err := q.Exec(ctx, `UPDATE access_links SET revoked_at = $2, token = NULL
		WHERE assignment_id = ANY($1) AND revoked_at IS NULL`, assignmentIDs, r.Now); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE auth_sessions s SET revoked_at = $2, revoked_by = $3, revoke_reason = $4
		FROM access_links l
		WHERE s.access_link_id = l.id AND l.assignment_id = ANY($1) AND s.revoked_at IS NULL`,
		assignmentIDs, r.Now, r.By, r.Reason)
	return err
}

// RevokeAssignments отзывает назначения (FR-AS-6).
func RevokeAssignments(ctx context.Context, q db.DBTX, ids []int64, userID int64, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE assignments SET revoked_at = $3, revoked_by = $2
		WHERE id = ANY($1) AND revoked_at IS NULL`, ids, userID, now)
	return err
}

// ExtendAssignments переносит срок (FR-AS-7); дедлайны идущих попыток — RecalcDeadlines.
func ExtendAssignments(ctx context.Context, q db.DBTX, ids []int64, endsAt time.Time, timeZone string) error {
	_, err := q.Exec(ctx, `UPDATE assignments SET ends_at = $2, time_zone = $3 WHERE id = ANY($1)`,
		ids, endsAt, timeZone)
	return err
}

// RecalcDeadlines пересчитывает окончание идущих попыток после продления (FR-AS-7).
func RecalcDeadlines(ctx context.Context, q db.DBTX, ids []int64) error {
	// LEAST пропускает NULL: без лимита времени попытка заканчивается в срок назначения.
	_, err := q.Exec(ctx, `UPDATE attempts t SET deadline_at = LEAST(t.started_at + x.time_limit_sec * interval '1 second', a.ends_at)
		FROM assignments a JOIN tests x ON x.id = a.test_id
		WHERE t.assignment_id = a.id AND a.id = ANY($1) AND t.status = 'in_progress'`, ids)
	return err
}

// AddExtraAttempt выдаёт ещё одну попытку (FR-AS-6).
func AddExtraAttempt(ctx context.Context, q db.DBTX, ids []int64) error {
	_, err := q.Exec(ctx, `UPDATE assignments SET extra_attempts = extra_attempts + 1 WHERE id = ANY($1)`, ids)
	return err
}

// ClientOfAssignment — клиент назначения для проверки области видимости.
func ClientOfAssignment(ctx context.Context, q db.DBTX, id int64) (int64, error) {
	var client int64
	err := q.QueryRow(ctx, `SELECT client_id FROM assignments WHERE id = $1`, id).Scan(&client)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return client, err
}
