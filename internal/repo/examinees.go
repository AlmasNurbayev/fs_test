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

// Examinee — сотрудник клиента (тестируемый) с логином своей учётной записи (FR-CL-4).
type Examinee struct {
	ID          int64
	ClientID    int64
	ClientName  string
	UserID      int64
	Login       string
	FullName    string
	Email       *string
	Position    *string
	Department  *string
	PersonnelNo *string
	IsActive    bool
	LastLoginAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// JobRecord — запись истории должностей и подразделений (FR-CL-8).
type JobRecord struct {
	ID         int64
	Position   *string
	Department *string
	ValidFrom  time.Time
	CreatedBy  *string // ФИО того, кто внёс
	CreatedAt  time.Time
}

const examineeColumns = `e.id, e.client_id, cl.name, e.user_id, u.login, e.full_name, e.email, e.position, e.department,
       e.personnel_no, e.is_active, u.last_login_at, e.created_at, e.updated_at`

func scanExaminee(row pgx.Row) (Examinee, error) {
	var x Examinee
	err := row.Scan(&x.ID, &x.ClientID, &x.ClientName, &x.UserID, &x.Login, &x.FullName, &x.Email, &x.Position, &x.Department,
		&x.PersonnelNo, &x.IsActive, &x.LastLoginAt, &x.CreatedAt, &x.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

const examineeFrom = ` FROM examinees e JOIN users u ON u.id = e.user_id JOIN clients cl ON cl.id = e.client_id`

// GetExaminee — сотрудник по ID.
func GetExaminee(ctx context.Context, q db.DBTX, id int64) (Examinee, error) {
	return scanExaminee(q.QueryRow(ctx,
		`SELECT `+examineeColumns+examineeFrom+` WHERE e.id = $1`, id))
}

// ExamineeByUser — сотрудник по своей учётной записи: профиль тестируемого на начальной странице.
func ExamineeByUser(ctx context.Context, q db.DBTX, userID int64) (Examinee, error) {
	return scanExaminee(q.QueryRow(ctx,
		`SELECT `+examineeColumns+examineeFrom+` WHERE e.user_id = $1`, userID))
}

// ExamineeSorts — поля сортировки списка сотрудников (NFR-P-5).
var ExamineeSorts = map[string]string{
	"full_name":  "lower(e.full_name)",
	"login":      "lower(u.login)",
	"created_at": "e.created_at",
	"client":     "lower(cl.name)",
}

// ExamineeFilter — фильтр сотрудников: одного клиента (ClientID) или всех клиентов
// в области видимости (ClientID = 0, All или IDs — FR-ROLE-2).
type ExamineeFilter struct {
	ClientID int64
	All      bool
	IDs      []int64
	Query    string
	IsActive *bool
	Sort     Sort
	Page     Page
}

// ListExaminees — страница сотрудников и общее число подходящих.
func ListExaminees(ctx context.Context, q db.DBTX, f ExamineeFilter) ([]Examinee, int, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := []string{"true"}
	switch {
	case f.ClientID != 0:
		where = append(where, "e.client_id = "+arg(f.ClientID))
	case !f.All:
		where = append(where, "e.client_id = ANY("+arg(f.IDs)+")")
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(e.full_name ILIKE "+p+" OR u.login ILIKE "+p+" OR e.personnel_no ILIKE "+p+
			" OR e.position ILIKE "+p+" OR e.department ILIKE "+p+")")
	}
	if f.IsActive != nil {
		where = append(where, "e.is_active = "+arg(*f.IsActive))
	}
	from := examineeFrom + ` WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `SELECT `+examineeColumns+from+` ORDER BY `+f.Sort.SQL(ExamineeSorts, "full_name")+
		`, e.id LIMIT `+arg(f.Page.Limit)+` OFFSET `+arg(f.Page.Offset), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Examinee, error) { return scanExaminee(r) })
	return list, total, err
}

// TakenLogins — занятые логины (в нижнем регистре), начинающиеся с одной из основ.
func TakenLogins(ctx context.Context, q db.DBTX, bases []string) (map[string]bool, error) {
	patterns := make([]string, len(bases))
	for i, b := range bases {
		patterns[i] = escapeLike(strings.ToLower(b)) + "%"
	}
	rows, err := q.Query(ctx, `SELECT lower(login) FROM users WHERE lower(login) LIKE ANY($1)`, patterns)
	if err != nil {
		return nil, err
	}
	logins, err := pgx.CollectRows(rows, pgx.RowTo[string])
	taken := make(map[string]bool, len(logins))
	for _, l := range logins {
		taken[l] = true
	}
	return taken, err
}

// NewExaminee — данные нового сотрудника; учётная запись создаётся отдельно (CreateUser).
type NewExaminee struct {
	ClientID    int64
	UserID      int64
	FullName    string
	Email       *string
	PersonnelNo *string
}

// CreateExaminee добавляет сотрудника и возвращает его ID.
func CreateExaminee(ctx context.Context, q db.DBTX, x NewExaminee) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO examinees (client_id, user_id, full_name, email, personnel_no)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		x.ClientID, x.UserID, x.FullName, x.Email, x.PersonnelNo).Scan(&id)
	return id, err
}

// ClientExaminees — все сотрудники клиента, включая заблокированных: по ним ищутся дубли
// при автогенерации (решение 70).
func ClientExaminees(ctx context.Context, q db.DBTX, clientID int64) ([]Examinee, error) {
	rows, err := q.Query(ctx, `SELECT `+examineeColumns+examineeFrom+` WHERE e.client_id = $1 ORDER BY e.id`, clientID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Examinee, error) { return scanExaminee(r) })
}

// PersonnelNoTaken — есть ли у клиента другой сотрудник с этим табельным номером.
func PersonnelNoTaken(ctx context.Context, q db.DBTX, clientID int64, personnelNo string, exceptID int64) (bool, error) {
	var taken bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM examinees WHERE client_id = $1 AND personnel_no = $2 AND id <> $3)`,
		clientID, personnelNo, exceptID).Scan(&taken)
	return taken, err
}

// UpdateExaminee меняет ФИО, e-mail, табельный номер и активность сотрудника и его учётной записи.
func UpdateExaminee(ctx context.Context, q db.DBTX, x Examinee, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE examinees SET full_name = $2, email = $3, personnel_no = $4, is_active = $5, updated_at = $6
		 WHERE id = $1`,
		x.ID, x.FullName, x.Email, x.PersonnelNo, x.IsActive, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return UpdateUserFields(ctx, q, x.UserID, x.FullName, x.Email, x.IsActive, now)
}

// AddJobRecord добавляет запись истории и пересчитывает текущие должность и подразделение:
// текущей считается запись с самой поздней датой начала (FR-CL-8).
func AddJobRecord(ctx context.Context, q db.DBTX, examineeID int64, position, department *string,
	validFrom time.Time, by int64, now time.Time) error {
	if _, err := q.Exec(ctx,
		`INSERT INTO examinee_job_history (examinee_id, position, department, valid_from, created_by)
		 VALUES ($1, $2, $3, $4, $5)`,
		examineeID, position, department, validFrom, by); err != nil {
		return err
	}
	_, err := q.Exec(ctx,
		`UPDATE examinees e SET position = h.position, department = h.department, updated_at = $2
		 FROM (SELECT position, department FROM examinee_job_history WHERE examinee_id = $1
		       ORDER BY valid_from DESC, id DESC LIMIT 1) h
		 WHERE e.id = $1`, examineeID, now)
	return err
}

// JobHistory — история должностей сотрудника, новые сверху.
func JobHistory(ctx context.Context, q db.DBTX, examineeID int64) ([]JobRecord, error) {
	rows, err := q.Query(ctx,
		`SELECT h.id, h.position, h.department, h.valid_from, u.full_name, h.created_at
		 FROM examinee_job_history h LEFT JOIN users u ON u.id = h.created_by
		 WHERE h.examinee_id = $1 ORDER BY h.valid_from DESC, h.id DESC`, examineeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (JobRecord, error) {
		var j JobRecord
		return j, r.Scan(&j.ID, &j.Position, &j.Department, &j.ValidFrom, &j.CreatedBy, &j.CreatedAt)
	})
}
