// Package repo — репозитории (слой repository): SQL пишется вручную, только параметризованный
// (NFR-S-8). Функции принимают db.DBTX и работают и с пулом, и внутри транзакции.
package repo

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// ErrNotFound — строки нет.
var ErrNotFound = errors.New("не найдено")

// User — пользователь с ролями и клиентами.
type User struct {
	ID            int64
	Login         string
	FullName      string
	Email         *string
	PreferredLang string
	IsActive      bool
	// MustChangePassword — пароль задал не сам пользователь (FR-AU-8).
	MustChangePassword bool
	LastLoginAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Roles              []auth.Role
	ClientIDs          []int64
}

const userColumns = `u.id, u.login, u.full_name, u.email, u.preferred_lang, u.is_active,
       u.must_change_password, u.last_login_at, u.created_at, u.updated_at,
       coalesce((SELECT array_agg(r.role ORDER BY r.role) FROM user_roles r WHERE r.user_id = u.id), '{}'),
       coalesce((SELECT array_agg(c.client_id ORDER BY c.client_id) FROM user_clients c WHERE c.user_id = u.id), '{}')`

func scanUser(row pgx.Row) (User, error) {
	var (
		u     User
		roles []string
	)
	err := row.Scan(&u.ID, &u.Login, &u.FullName, &u.Email, &u.PreferredLang, &u.IsActive,
		&u.MustChangePassword, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt, &roles, &u.ClientIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	u.Roles = make([]auth.Role, len(roles))
	for i, r := range roles {
		u.Roles[i] = auth.Role(r)
	}
	return u, err
}

// GetUser — пользователь по ID.
func GetUser(ctx context.Context, q db.DBTX, id int64) (User, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = $1`, id))
}

// LoginCandidate — данные для проверки пароля.
type LoginCandidate struct {
	ID           int64
	PasswordHash *string
	IsActive     bool
}

// FindForLogin ищет пользователя по логину без учёта регистра, а если не нашёлся
// и введён e-mail — по e-mail, но только когда он однозначен (FR-AU-1).
func FindForLogin(ctx context.Context, q db.DBTX, login string) (LoginCandidate, error) {
	var c LoginCandidate
	err := q.QueryRow(ctx,
		`SELECT id, password_hash, is_active FROM users WHERE lower(login) = lower($1)`, login,
	).Scan(&c.ID, &c.PasswordHash, &c.IsActive)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) || !strings.Contains(login, "@") {
		if errors.Is(err, pgx.ErrNoRows) {
			return c, ErrNotFound
		}
		return c, err
	}
	rows, err := q.Query(ctx,
		`SELECT id, password_hash, is_active FROM users WHERE lower(email) = lower($1) LIMIT 2`, login)
	if err != nil {
		return c, err
	}
	found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (LoginCandidate, error) {
		var c LoginCandidate
		return c, r.Scan(&c.ID, &c.PasswordHash, &c.IsActive)
	})
	if err != nil {
		return c, err
	}
	if len(found) != 1 {
		return c, ErrNotFound
	}
	return found[0], nil
}

// UserFilter — фильтр списка пользователей.
type UserFilter struct {
	Query    string
	Role     auth.Role
	IsActive *bool
	// WithoutExaminees — без тестируемых: они ведутся на странице сотрудников клиентов.
	WithoutExaminees bool
	Limit            int
	Offset           int
}

// ListUsers — страница пользователей по логину и общее число подходящих.
func ListUsers(ctx context.Context, q db.DBTX, f UserFilter) ([]User, int, error) {
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(u.login ILIKE "+p+" OR u.full_name ILIKE "+p+" OR u.email ILIKE "+p+")")
	}
	if f.Role != "" {
		where = append(where, "EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role = "+arg(string(f.Role))+")")
	}
	if f.IsActive != nil {
		where = append(where, "u.is_active = "+arg(*f.IsActive))
	}
	if f.WithoutExaminees {
		where = append(where, "NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role = 'examinee')")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM users u`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := `SELECT ` + userColumns + ` FROM users u` + cond +
		` ORDER BY lower(u.login) LIMIT ` + arg(f.Limit) + ` OFFSET ` + arg(f.Offset)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	users, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (User, error) { return scanUser(r) })
	return users, total, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// NewUser — данные для создания пользователя.
type NewUser struct {
	Login              string
	FullName           string
	Email              *string
	PasswordHash       string
	MustChangePassword bool
}

// CreateUser добавляет пользователя и возвращает его ID.
func CreateUser(ctx context.Context, q db.DBTX, u NewUser) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO users (login, full_name, email, password_hash, must_change_password)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		u.Login, u.FullName, u.Email, u.PasswordHash, u.MustChangePassword).Scan(&id)
	return id, err
}

// UpdateUserFields меняет ФИО, e-mail и признак активности.
func UpdateUserFields(ctx context.Context, q db.DBTX, id int64, fullName string, email *string, active bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE users SET full_name = $2, email = $3, is_active = $4, updated_at = $5 WHERE id = $1`,
		id, fullName, email, active, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetRoles заменяет роли пользователя.
func SetRoles(ctx context.Context, q db.DBTX, id int64, roles []auth.Role) error {
	if _, err := q.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, id); err != nil {
		return err
	}
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	_, err := q.Exec(ctx,
		`INSERT INTO user_roles (user_id, role) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`, id, names)
	return err
}

// SetClients заменяет клиентов пользователя (FR-ROLE-2).
func SetClients(ctx context.Context, q db.DBTX, id int64, clientIDs []int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM user_clients WHERE user_id = $1`, id); err != nil {
		return err
	}
	if len(clientIDs) == 0 {
		return nil
	}
	_, err := q.Exec(ctx,
		`INSERT INTO user_clients (user_id, client_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`,
		id, clientIDs)
	return err
}

// GetPasswordHash — текущий хеш пароля пользователя.
func GetPasswordHash(ctx context.Context, q db.DBTX, id int64) (*string, error) {
	var h *string
	err := q.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, id).Scan(&h)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return h, err
}

// SetPasswordHash задаёт новый хеш пароля. mustChange — пароль задал не сам пользователь,
// при следующем входе его нужно сменить (FR-AU-8).
func SetPasswordHash(ctx context.Context, q db.DBTX, id int64, hash string, mustChange bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE users SET password_hash = $2, must_change_password = $3, updated_at = $4 WHERE id = $1`,
		id, hash, mustChange, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetPreferredLang сохраняет выбранный язык (FR-LANG-6).
func SetPreferredLang(ctx context.Context, q db.DBTX, id int64, lang string, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE users SET preferred_lang = $2, updated_at = $3 WHERE id = $1`, id, lang, now)
	return err
}

// MarkLogin запоминает время успешного входа.
func MarkLogin(ctx context.Context, q db.DBTX, id int64, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE users SET last_login_at = $2 WHERE id = $1`, id, now)
	return err
}

// LockActiveAdmins блокирует строки активных администраторов до конца транзакции и
// возвращает их ID: так два одновременных изменения не оставят систему без администратора.
func LockActiveAdmins(ctx context.Context, tx pgx.Tx) ([]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT u.id FROM users u
		WHERE u.is_active AND EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.role = 'admin')
		ORDER BY u.id
		FOR UPDATE OF u`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// HasActiveAdmin — есть ли хотя бы один активный администратор.
func HasActiveAdmin(ctx context.Context, q db.DBTX) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users u JOIN user_roles r ON r.user_id = u.id
		               WHERE u.is_active AND r.role = 'admin')`).Scan(&ok)
	return ok, err
}

// ExamineeClientID — клиент тестируемого по его учётной записи; ErrNotFound — не тестируемый.
func ExamineeClientID(ctx context.Context, q db.DBTX, userID int64) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `SELECT client_id FROM examinees WHERE user_id = $1`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// UserExists — есть ли пользователь.
func UserExists(ctx context.Context, q db.DBTX, id int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}
