package repo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// LinkTarget — куда ведёт одноразовая ссылка и можно ли по ней войти (FR-AS-4).
type LinkTarget struct {
	LinkID       int64
	AssignmentID int64
	UserID       int64
	Revoked      bool // отозвана ссылка или назначение
	Used         bool // попытка по этой ссылке завершена
	Active       bool // сотрудник и его учётная запись не заблокированы
	StartsAt     *time.Time
	EndsAt       time.Time
	TimeZone     string
	Deadline     *time.Time // дедлайн идущей попытки этой ссылки
}

// FindAccessLink находит ссылку по хешу токена и блокирует её и назначение FOR SHARE: пока
// открывается сессия, их не отзовут, а отзыв после фиксации увидит и эту сессию.
func FindAccessLink(ctx context.Context, q db.DBTX, tokenHash []byte) (LinkTarget, error) {
	var t LinkTarget
	err := q.QueryRow(ctx, `
		SELECT l.id, a.id, u.id, l.revoked_at IS NOT NULL OR a.revoked_at IS NOT NULL,
		       EXISTS (SELECT 1 FROM attempts t WHERE t.access_link_id = l.id AND t.status = 'finished'),
		       e.is_active AND u.is_active, a.starts_at, a.ends_at, a.time_zone,
		       (SELECT t.deadline_at FROM attempts t WHERE t.access_link_id = l.id AND t.status = 'in_progress')
		FROM access_links l
		JOIN assignments a ON a.id = l.assignment_id
		JOIN examinees e ON e.id = a.examinee_id
		JOIN users u ON u.id = e.user_id
		WHERE l.token_hash = $1
		FOR SHARE OF l, a`, tokenHash,
	).Scan(&t.LinkID, &t.AssignmentID, &t.UserID, &t.Revoked, &t.Used, &t.Active, &t.StartsAt, &t.EndsAt, &t.TimeZone, &t.Deadline)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// MyAssignment — назначение глазами тестируемого (FR-AT-1, FR-AT-2): только то, что можно
// знать до старта; вопросов, тем и результата здесь нет.
type MyAssignment struct {
	ID            int64
	Name          *string
	NameKK        *string
	Description   *string
	DescriptionKK *string
	LangRU        bool
	LangKK        bool
	QuestionCount int
	TimeLimitSec  *int
	PassMode      string
	PassScore     float64
	StartsAt      *time.Time
	EndsAt        time.Time
	TimeZone      string
	AttemptsTotal int
	AttemptsUsed  int
	InProgress    bool
	AttemptID     *int64 // последняя попытка; по ссылке — только попытка этой ссылки
	Visibility    string // что тестируемый видит после попытки (FR-T-10)
	// Последняя попытка: статус и итог (баллы и процент — в сотых долях).
	LastStatus   *string
	LastScore    *int64
	LastMaxScore *int64
	LastPercent  *int64
	LastPassed   *bool
	LastAnnulled bool
}

// MyAssignments — назначения сотрудника с учётной записью userID, кроме отозванных;
// only и linkID ≠ 0 — сессия по ссылке: одно назначение и только попытка этой ссылки.
func MyAssignments(ctx context.Context, q db.DBTX, userID, only, linkID int64, limit int) ([]MyAssignment, error) {
	rows, err := q.Query(ctx, `
		SELECT a.id, x.name, x.name_kk, x.description, x.description_kk, x.lang_ru, x.lang_kk,
		       CASE x.question_source
		           WHEN 'list' THEN x.list_count
		           ELSE (SELECT coalesce(sum(r.question_count), 0) FROM test_rules r WHERE r.test_id = x.id)
		       END::int,
		       x.time_limit_sec, x.pass_mode, x.pass_score::float8, a.starts_at, a.ends_at, a.time_zone,
		       a.max_attempts + a.extra_attempts, s.used, s.running > 0,
		       last.id, x.result_visibility, last.status, last.score, last.max_score, last.percent, last.passed,
		       coalesce(last.annulled, false)
		FROM assignments a
		JOIN examinees e ON e.id = a.examinee_id
		JOIN tests x ON x.id = a.test_id
		CROSS JOIN LATERAL (
		    SELECT count(*)::int AS used, count(*) FILTER (WHERE t.status = 'in_progress') AS running
		    FROM attempts t WHERE t.assignment_id = a.id) s
		LEFT JOIN LATERAL (
		    SELECT t.id, t.status, (t.score * 100)::bigint AS score, (t.max_score * 100)::bigint AS max_score,
		           (t.percent * 100)::bigint AS percent, t.passed, t.annulled_at IS NOT NULL AS annulled
		    FROM attempts t WHERE t.assignment_id = a.id AND ($4 = 0 OR t.access_link_id = $4)
		    ORDER BY t.number DESC LIMIT 1) last ON true
		WHERE e.user_id = $1 AND a.revoked_at IS NULL AND ($2 = 0 OR a.id = $2)
		ORDER BY a.ends_at DESC, a.id DESC
		LIMIT $3`, userID, only, limit, linkID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyAssignment, error) {
		var a MyAssignment
		err := r.Scan(&a.ID, &a.Name, &a.NameKK, &a.Description, &a.DescriptionKK, &a.LangRU, &a.LangKK,
			&a.QuestionCount, &a.TimeLimitSec, &a.PassMode, &a.PassScore, &a.StartsAt, &a.EndsAt, &a.TimeZone,
			&a.AttemptsTotal, &a.AttemptsUsed, &a.InProgress, &a.AttemptID, &a.Visibility, &a.LastStatus,
			&a.LastScore, &a.LastMaxScore, &a.LastPercent, &a.LastPassed, &a.LastAnnulled)
		return a, err
	})
}
