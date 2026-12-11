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

// CertificateCandidate — попытка, которой положен сертификат (FR-RE-6, решение 130): первая
// сдавшая и не аннулированная попытка назначения в тестировании с выдачей сертификатов, если
// у назначения нет действующего сертификата.
type CertificateCandidate struct {
	AttemptID    int64
	AssignmentID int64
}

// CertificateCandidates — кандидаты среди назначений assignmentIDs или всех назначений
// тестирования testID (0 — не ограничивает), по порядку завершения попыток.
func CertificateCandidates(ctx context.Context, q db.DBTX, assignmentIDs []int64, testID int64) ([]CertificateCandidate, error) {
	rows, err := q.Query(ctx, `SELECT c.id, c.assignment_id FROM (
    SELECT DISTINCT ON (t.assignment_id) t.id, t.assignment_id, t.finished_at
    FROM attempts t
    JOIN assignments a ON a.id = t.assignment_id
    JOIN tests x ON x.id = a.test_id
    WHERE (t.assignment_id = ANY($1) OR a.test_id = $2)
      AND x.issue_certificate AND t.passed AND t.annulled_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM certificates c JOIN attempts t2 ON t2.id = c.attempt_id
                      WHERE t2.assignment_id = t.assignment_id AND c.revoked_at IS NULL)
      AND NOT EXISTS (SELECT 1 FROM certificates c WHERE c.attempt_id = t.id)
    ORDER BY t.assignment_id, t.finished_at, t.id
) c ORDER BY c.finished_at, c.id`, assignmentIDs, testID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CertificateCandidate])
}

// LockCertificateCounter блокирует счётчик номеров года до конца транзакции: выдачи
// сертификатов идут по очереди, номера не повторяются и не пропускаются.
func LockCertificateCounter(ctx context.Context, tx pgx.Tx, year int) error {
	_, err := tx.Exec(ctx, `INSERT INTO certificate_counters (year, last_value) VALUES ($1, 0)
ON CONFLICT (year) DO UPDATE SET last_value = certificate_counters.last_value`, year)
	return err
}

// ReserveCertificateNumbers берёт n номеров года и возвращает первый из них.
func ReserveCertificateNumbers(ctx context.Context, tx pgx.Tx, year, n int) (int64, error) {
	var last int64
	err := tx.QueryRow(ctx, `UPDATE certificate_counters SET last_value = last_value + $2 WHERE year = $1
RETURNING last_value`, year, n).Scan(&last)
	return last - int64(n) + 1, err
}

// InsertCertificate записывает сертификат в реестр.
func InsertCertificate(ctx context.Context, tx pgx.Tx, attemptID int64, number string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO certificates (number, attempt_id, issued_at) VALUES ($1, $2, $3)`,
		number, attemptID, now)
	return err
}

// Certificate — сертификат реестра.
type Certificate struct {
	ID        int64
	Number    string
	IssuedAt  time.Time
	RevokedAt *time.Time
}

// AttemptCertificate — сертификат попытки; нет — nil.
func AttemptCertificate(ctx context.Context, q db.DBTX, attemptID int64) (*Certificate, error) {
	var c Certificate
	err := q.QueryRow(ctx, `SELECT id, number, issued_at, revoked_at FROM certificates WHERE attempt_id = $1`,
		attemptID).Scan(&c.ID, &c.Number, &c.IssuedAt, &c.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// CertificateRow — сертификат с попыткой, сотрудником и тестированием (реестр, PDF).
type CertificateRow struct {
	Certificate
	Attempt AttemptRow
}

var certificateRowSelect = `SELECT c.id, c.number, c.issued_at, c.revoked_at, ` +
	strings.TrimPrefix(attemptRowSelect, "SELECT ") + `
JOIN certificates c ON c.attempt_id = t.id`

func scanCertificateRow(row pgx.CollectableRow) (CertificateRow, error) {
	var c CertificateRow
	err := row.Scan(append([]any{&c.ID, &c.Number, &c.IssuedAt, &c.RevokedAt}, c.Attempt.dest()...)...)
	return c, err
}

// GetCertificate — сертификат по ID.
func GetCertificate(ctx context.Context, q db.DBTX, id int64) (CertificateRow, error) {
	rows, err := q.Query(ctx, certificateRowSelect+` WHERE c.id = $1`, id)
	if err != nil {
		return CertificateRow{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanCertificateRow)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// CertificateFilter — отбор реестра сертификатов; нули и пустые строки не ограничивают.
type CertificateFilter struct {
	ClientID  int64
	ProjectID int64
	TestID    int64
	Query     string // номер, ФИО или логин
	Status    string // valid, revoked
	From, To  *time.Time
	All       bool // без ограничения по клиентам; иначе только IDs (FR-ROLE-2)
	IDs       []int64
	Sort      Sort
	Page      Page
}

// CertificateSorts — поля сортировки реестра.
var CertificateSorts = map[string]string{
	"issued_at": "c.issued_at",
	"number":    "c.number",
	"full_name": "lower(e.full_name)",
}

// CertificateStatuses — состояния сертификата в отборе.
var CertificateStatuses = []string{"valid", "revoked"}

// ListCertificates — страница реестра и общее число.
func ListCertificates(ctx context.Context, q db.DBTX, f CertificateFilter) ([]CertificateRow, int, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := []string{"true"}
	if !f.All {
		where = append(where, "a.client_id = ANY("+arg(f.IDs)+")")
	}
	for column, id := range map[string]int64{"a.client_id": f.ClientID, "x.project_id": f.ProjectID, "a.test_id": f.TestID} {
		if id != 0 {
			where = append(where, column+" = "+arg(id))
		}
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(c.number ILIKE "+p+" OR e.full_name ILIKE "+p+" OR u.login ILIKE "+p+")")
	}
	switch f.Status {
	case "valid":
		where = append(where, "c.revoked_at IS NULL")
	case "revoked":
		where = append(where, "c.revoked_at IS NOT NULL")
	}
	if f.From != nil {
		where = append(where, "c.issued_at >= "+arg(*f.From))
	}
	if f.To != nil {
		where = append(where, "c.issued_at < "+arg(*f.To))
	}
	from := ` WHERE ` + strings.Join(where, " AND ")

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM certificates c
JOIN attempts t ON t.id = c.attempt_id
JOIN assignments a ON a.id = t.assignment_id
JOIN tests x ON x.id = a.test_id
JOIN examinees e ON e.id = a.examinee_id
JOIN users u ON u.id = e.user_id`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, certificateRowSelect+from+` ORDER BY `+f.Sort.SQL(CertificateSorts, "issued_at")+
		`, c.id DESC LIMIT `+arg(f.Page.Limit)+` OFFSET `+arg(f.Page.Offset), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, scanCertificateRow)
	return list, total, err
}
