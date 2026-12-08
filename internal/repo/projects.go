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

// Project — проект клиента: контейнер тестирований и назначений (FR-PT-1).
type Project struct {
	ID          int64
	ClientID    int64
	ClientName  string
	Name        string
	Description *string
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProjectFields — изменяемые поля проекта. Клиент проекта не меняется (FR-PT-2a — v1.1).
type ProjectFields struct {
	Name        string
	Description *string
}

const projectColumns = `p.id, p.client_id, cl.name, p.name, p.description, p.is_active, p.created_at, p.updated_at`

const projectFrom = ` FROM projects p JOIN clients cl ON cl.id = p.client_id`

func scanProject(row pgx.Row) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.ClientID, &p.ClientName, &p.Name, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// GetProject — проект по ID.
func GetProject(ctx context.Context, q db.DBTX, id int64) (Project, error) {
	return scanProject(q.QueryRow(ctx, `SELECT `+projectColumns+projectFrom+` WHERE p.id = $1`, id))
}

// LockProject не даёт менять проект, пока в нём что-то создают.
func LockProject(ctx context.Context, q db.DBTX, id int64) error {
	var found int64
	err := q.QueryRow(ctx, `SELECT id FROM projects WHERE id = $1 FOR SHARE`, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ProjectSorts — допустимые поля сортировки списка проектов (NFR-P-5).
var ProjectSorts = map[string]string{
	"name":       "lower(p.name)",
	"client":     "lower(cl.name)",
	"created_at": "p.created_at",
}

// ProjectFilter — фильтр списка проектов.
type ProjectFilter struct {
	ClientID int64 // 0 — все клиенты в области видимости
	Query    string
	IsActive *bool
	// All — без ограничения по клиентам; иначе только IDs (область видимости, FR-ROLE-2).
	All  bool
	IDs  []int64
	Sort Sort
	Page Page
}

// ListProjects — страница проектов и общее число подходящих.
func ListProjects(ctx context.Context, q db.DBTX, f ProjectFilter) ([]Project, int, error) {
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if !f.All {
		where = append(where, "p.client_id = ANY("+arg(f.IDs)+")")
	}
	if f.ClientID != 0 {
		where = append(where, "p.client_id = "+arg(f.ClientID))
	}
	if f.Query != "" {
		where = append(where, "p.name ILIKE "+arg("%"+escapeLike(f.Query)+"%"))
	}
	if f.IsActive != nil {
		where = append(where, "p.is_active = "+arg(*f.IsActive))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*)`+projectFrom+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := `SELECT ` + projectColumns + projectFrom + cond +
		` ORDER BY ` + f.Sort.SQL(ProjectSorts, "name") + `, p.id LIMIT ` + arg(f.Page.Limit) + ` OFFSET ` + arg(f.Page.Offset)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Project, error) { return scanProject(r) })
	return list, total, err
}

// CreateProject добавляет проект клиента и возвращает его ID.
func CreateProject(ctx context.Context, q db.DBTX, clientID int64, f ProjectFields) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO projects (client_id, name, description) VALUES ($1, $2, $3) RETURNING id`,
		clientID, f.Name, f.Description).Scan(&id)
	return id, err
}

// UpdateProject меняет поля и признак активности проекта.
func UpdateProject(ctx context.Context, q db.DBTX, id int64, f ProjectFields, active bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE projects SET name = $2, description = $3, is_active = $4, updated_at = $5 WHERE id = $1`,
		id, f.Name, f.Description, active, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteProject удаляет проект. Если на него ссылаются тестирования, база отклонит удаление
// по внешнему ключу.
func DeleteProject(ctx context.Context, q db.DBTX, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
