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

// Client — клиент организатора (FR-CL-1).
type Client struct {
	ID          int64
	Code        string
	Name        string
	INN         *string
	ContactName *string
	Email       *string
	Phone       *string
	Note        *string
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ClientFields — изменяемые поля клиента.
type ClientFields struct {
	Code        string
	Name        string
	INN         *string
	ContactName *string
	Email       *string
	Phone       *string
	Note        *string
}

const clientColumns = `c.id, c.code, c.name, c.inn, c.contact_name, c.email, c.phone, c.note,
       c.is_active, c.created_at, c.updated_at`

func scanClient(row pgx.Row) (Client, error) {
	var c Client
	err := row.Scan(&c.ID, &c.Code, &c.Name, &c.INN, &c.ContactName, &c.Email, &c.Phone, &c.Note,
		&c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// GetClient — клиент по ID.
func GetClient(ctx context.Context, q db.DBTX, id int64) (Client, error) {
	return scanClient(q.QueryRow(ctx, `SELECT `+clientColumns+` FROM clients c WHERE c.id = $1`, id))
}

// GetClientForUpdate — клиент с блокировкой строки до конца транзакции: переход
// в архив и обратно должен видеть статус, который не поменяет параллельный запрос.
func GetClientForUpdate(ctx context.Context, q db.DBTX, id int64) (Client, error) {
	return scanClient(q.QueryRow(ctx, `SELECT `+clientColumns+` FROM clients c WHERE c.id = $1 FOR UPDATE`, id))
}

// ClientSorts — допустимые поля сортировки списка клиентов (NFR-P-5).
var ClientSorts = map[string]string{
	"name":       "lower(c.name)",
	"code":       "lower(c.code)",
	"created_at": "c.created_at",
}

// ClientFilter — фильтр списка клиентов.
type ClientFilter struct {
	Query    string
	IsActive *bool
	// All — без ограничения по клиентам; иначе только IDs (область видимости, FR-ROLE-2).
	All  bool
	IDs  []int64
	Sort Sort
	Page Page
}

// ListClients — страница клиентов и общее число подходящих.
func ListClients(ctx context.Context, q db.DBTX, f ClientFilter) ([]Client, int, error) {
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if !f.All {
		where = append(where, "c.id = ANY("+arg(f.IDs)+")")
	}
	if f.Query != "" {
		p := arg("%" + escapeLike(f.Query) + "%")
		where = append(where, "(c.name ILIKE "+p+" OR c.code ILIKE "+p+")")
	}
	if f.IsActive != nil {
		where = append(where, "c.is_active = "+arg(*f.IsActive))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM clients c`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := `SELECT ` + clientColumns + ` FROM clients c` + cond +
		` ORDER BY ` + f.Sort.SQL(ClientSorts, "name") + `, c.id LIMIT ` + arg(f.Page.Limit) + ` OFFSET ` + arg(f.Page.Offset)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Client, error) { return scanClient(r) })
	return list, total, err
}

// CreateClient добавляет клиента и возвращает его ID.
func CreateClient(ctx context.Context, q db.DBTX, f ClientFields) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO clients (code, name, inn, contact_name, email, phone, note)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		f.Code, f.Name, f.INN, f.ContactName, f.Email, f.Phone, f.Note).Scan(&id)
	return id, err
}

// UpdateClient меняет поля и признак активности клиента.
func UpdateClient(ctx context.Context, q db.DBTX, id int64, f ClientFields, active bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE clients SET code = $2, name = $3, inn = $4, contact_name = $5, email = $6, phone = $7,
		        note = $8, is_active = $9, updated_at = $10
		 WHERE id = $1`,
		id, f.Code, f.Name, f.INN, f.ContactName, f.Email, f.Phone, f.Note, active, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ArchiveClientContent архивирует проекты и материалы клиента в банке: темы и вопросы
// (FR-CL-3, FR-OWN-6). Возврат клиента из архива их не восстанавливает.
func ArchiveClientContent(ctx context.Context, q db.DBTX, id int64, now time.Time) error {
	for _, sql := range []string{
		`UPDATE projects SET is_active = false, updated_at = $2 WHERE client_id = $1 AND is_active`,
		`UPDATE topics SET is_active = false, updated_at = $2 WHERE owner_client_id = $1 AND is_active`,
		`UPDATE questions SET is_active = false, updated_at = $2 WHERE owner_client_id = $1 AND is_active`,
	} {
		if _, err := q.Exec(ctx, sql, id, now); err != nil {
			return err
		}
	}
	return nil
}

// BlockClientExaminees блокирует вход всех активных сотрудников клиента и завершает
// их сессии (решение 67). Возврат клиента из архива их не разблокирует.
func BlockClientExaminees(ctx context.Context, q db.DBTX, id int64, r Revocation) error {
	for _, sql := range []string{
		`UPDATE examinees SET is_active = false, updated_at = $2 WHERE client_id = $1 AND is_active`,
		// Вход проверяет users.is_active, поэтому учётная запись блокируется отдельно.
		`UPDATE users u SET is_active = false, updated_at = $2
		 FROM examinees e WHERE e.user_id = u.id AND e.client_id = $1 AND u.is_active`,
	} {
		if _, err := q.Exec(ctx, sql, id, r.Now); err != nil {
			return err
		}
	}
	_, err := q.Exec(ctx,
		`UPDATE auth_sessions s SET revoked_at = $2, revoked_by = $3, revoke_reason = $4
		 FROM examinees e
		 WHERE e.user_id = s.user_id AND e.client_id = $1 AND s.revoked_at IS NULL AND s.expires_at > $2`,
		id, r.Now, r.By, r.Reason)
	return err
}

// IsLastClientOfManager — единственный ли это клиент у какого-нибудь менеджера. Без него
// менеджер остался бы без привязок, а значит видел бы всех клиентов (FR-ROLE-2).
func IsLastClientOfManager(ctx context.Context, q db.DBTX, id int64) (bool, error) {
	var last bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM user_clients uc
		   WHERE uc.client_id = $1
		     AND NOT EXISTS (SELECT 1 FROM user_clients o WHERE o.user_id = uc.user_id AND o.client_id <> $1))`,
		id).Scan(&last)
	return last, err
}

// DeleteClient удаляет клиента, привязки к нему пользователей и его картинки, не
// прикреплённые к вопросам (загружены и не сохранены в вопросе). Если на клиента ссылаются
// другие данные, база отклонит удаление по внешнему ключу.
func DeleteClient(ctx context.Context, q db.DBTX, id int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM user_clients WHERE client_id = $1`, id); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `DELETE FROM images i WHERE i.owner_client_id = $1
AND NOT EXISTS (SELECT 1 FROM question_images qi WHERE qi.image_id = i.id)`, id); err != nil {
		return err
	}
	tag, err := q.Exec(ctx, `DELETE FROM clients WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// AddUserClient привязывает клиента к пользователю (FR-ROLE-2).
func AddUserClient(ctx context.Context, q db.DBTX, userID, clientID int64) error {
	_, err := q.Exec(ctx,
		`INSERT INTO user_clients (user_id, client_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, clientID)
	return err
}

// ClientManager — менеджер, который видит клиента (решение 114): привязан к нему или не
// ограничен списком клиентов (AllClients).
type ClientManager struct {
	ID         int64
	Login      string
	FullName   string
	IsActive   bool
	AllClients bool
}

// ListClientManagers — менеджеры клиента: сначала привязанные, затем видящие всех клиентов.
func ListClientManagers(ctx context.Context, q db.DBTX, clientID int64) ([]ClientManager, error) {
	rows, _ := q.Query(ctx, `
SELECT u.id, u.login, u.full_name, u.is_active,
       NOT EXISTS (SELECT 1 FROM user_clients c WHERE c.user_id = u.id) AS all_clients
FROM users u
JOIN user_roles r ON r.user_id = u.id AND r.role = 'manager'
WHERE EXISTS (SELECT 1 FROM user_clients c WHERE c.user_id = u.id AND c.client_id = $1)
   OR NOT EXISTS (SELECT 1 FROM user_clients c WHERE c.user_id = u.id)
ORDER BY all_clients, u.full_name, u.id`, clientID)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ClientManager, error) {
		var m ClientManager
		err := row.Scan(&m.ID, &m.Login, &m.FullName, &m.IsActive, &m.AllClients)
		return m, err
	})
}
