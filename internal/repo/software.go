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

// Software — программный продукт из справочника (FR-PT-7).
type Software struct {
	ID            int64
	Name          string
	ShortName     string
	IsActive      bool
	VersionsCount int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SoftwareFields — изменяемые поля ПО.
type SoftwareFields struct {
	Name      string
	ShortName string
}

// SoftwareVersion — версия ПО: мажор, минор и релиз (FR-PT-7, решение 71).
type SoftwareVersion struct {
	ID         int64
	SoftwareID int64
	Major      int
	Minor      int
	Release    int
	IsActive   bool
	CreatedAt  time.Time
}

const softwareColumns = `s.id, s.name, s.short_name, s.is_active,
       (SELECT count(*) FROM software_versions v WHERE v.software_id = s.id), s.created_at, s.updated_at`

func scanSoftware(row pgx.Row) (Software, error) {
	var s Software
	err := row.Scan(&s.ID, &s.Name, &s.ShortName, &s.IsActive, &s.VersionsCount, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

// GetSoftware — ПО по ID.
func GetSoftware(ctx context.Context, q db.DBTX, id int64) (Software, error) {
	return scanSoftware(q.QueryRow(ctx, `SELECT `+softwareColumns+` FROM software s WHERE s.id = $1`, id))
}

// SoftwareSorts — допустимые поля сортировки справочника ПО (NFR-P-5).
var SoftwareSorts = map[string]string{
	"name":       "lower(s.name)",
	"short_name": "lower(s.short_name)",
	"created_at": "s.created_at",
}

// SoftwareFilter — фильтр справочника ПО.
type SoftwareFilter struct {
	Query    string
	IsActive *bool
	Sort     Sort
	Page     Page
}

// ListSoftware — страница справочника ПО и общее число подходящих.
func ListSoftware(ctx context.Context, q db.DBTX, f SoftwareFilter) ([]Software, int, error) {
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
		where = append(where, "(s.name ILIKE "+p+" OR s.short_name ILIKE "+p+")")
	}
	if f.IsActive != nil {
		where = append(where, "s.is_active = "+arg(*f.IsActive))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM software s`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := `SELECT ` + softwareColumns + ` FROM software s` + cond +
		` ORDER BY ` + f.Sort.SQL(SoftwareSorts, "name") + `, s.id LIMIT ` + arg(f.Page.Limit) + ` OFFSET ` + arg(f.Page.Offset)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Software, error) { return scanSoftware(r) })
	return list, total, err
}

// CreateSoftware добавляет ПО и возвращает его ID.
func CreateSoftware(ctx context.Context, q db.DBTX, f SoftwareFields) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO software (name, short_name) VALUES ($1, $2) RETURNING id`,
		f.Name, f.ShortName).Scan(&id)
	return id, err
}

// UpdateSoftware меняет поля и признак активности ПО.
func UpdateSoftware(ctx context.Context, q db.DBTX, id int64, f SoftwareFields, active bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE software SET name = $2, short_name = $3, is_active = $4, updated_at = $5 WHERE id = $1`,
		id, f.Name, f.ShortName, active, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteSoftware удаляет ПО. Если на него ссылаются версии, вопросы или тестирования, база
// отклонит удаление по внешнему ключу.
func DeleteSoftware(ctx context.Context, q db.DBTX, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM software WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

const versionColumns = `v.id, v.software_id, v.major, v.minor, v.release, v.is_active, v.created_at`

func scanVersion(row pgx.Row) (SoftwareVersion, error) {
	var v SoftwareVersion
	err := row.Scan(&v.ID, &v.SoftwareID, &v.Major, &v.Minor, &v.Release, &v.IsActive, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

// GetVersion — версия ПО по ID.
func GetVersion(ctx context.Context, q db.DBTX, id int64) (SoftwareVersion, error) {
	return scanVersion(q.QueryRow(ctx, `SELECT `+versionColumns+` FROM software_versions v WHERE v.id = $1`, id))
}

// ListVersions — все версии ПО по возрастанию номера. Версий у одного ПО немного,
// поэтому список без страниц.
func ListVersions(ctx context.Context, q db.DBTX, softwareID int64) ([]SoftwareVersion, error) {
	rows, err := q.Query(ctx,
		`SELECT `+versionColumns+` FROM software_versions v WHERE v.software_id = $1 ORDER BY v.sort_key`, softwareID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SoftwareVersion, error) { return scanVersion(r) })
}

// CreateVersion добавляет версию ПО и возвращает её ID.
func CreateVersion(ctx context.Context, q db.DBTX, softwareID int64, major, minor, release int) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO software_versions (software_id, major, minor, release) VALUES ($1, $2, $3, $4) RETURNING id`,
		softwareID, major, minor, release).Scan(&id)
	return id, err
}

// SetVersionActive меняет признак активности версии. Номера версии не меняются:
// на них ссылаются вопросы и тестирования.
func SetVersionActive(ctx context.Context, q db.DBTX, id int64, active bool) error {
	tag, err := q.Exec(ctx, `UPDATE software_versions SET is_active = $2 WHERE id = $1`, id, active)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteVersion удаляет версию. Если на неё ссылаются вопросы или тестирования, база отклонит
// удаление по внешнему ключу.
func DeleteVersion(ctx context.Context, q db.DBTX, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM software_versions WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
