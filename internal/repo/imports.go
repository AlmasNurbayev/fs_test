package repo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Состояния и режимы импорта (FR-IMP-5, FR-IMP-6, FR-IMP-7).
const (
	ImportPreview   = "preview"
	ImportCommitted = "committed"
	ImportCancelled = "cancelled" //nolint:misspell // значение CHECK-ограничения в 000001_init
	ImportFailed    = "failed"

	ImportModeAdd = "add"
	// ImportModeAddUpdate — прежний режим «добавить и обновить»: остался только у загруженных
	// раньше записей журнала, новые импорты его не используют (решение 113).
	ImportModeAddUpdate = "add_update"
	// ImportModeUpdate — «обновить существующие»: вопросы по ID, без темы, владельца и ПО.
	ImportModeUpdate = "update"
)

// Import — запись журнала импортов: параметры формы, исходный файл и итог.
type Import struct {
	ID            int64
	Status        string
	Mode          string
	OwnerClientID *int64
	OwnerName     *string
	TopicID       *int64 // nil — режим «обновить существующие» (решение 113)
	TopicName     *string
	SoftwareID    *int64
	SoftwareName  *string
	VersionFromID *int64
	VersionToID   *int64
	FileName      string
	FilePath      *string // имя файла в каталоге импорта (TEMP_DIR/imports); nil — файл удалён
	FileSize      int64
	FileSHA256    []byte
	Created       int
	Updated       int
	Skipped       int
	Errors        int
	Report        []byte // JSON: проблемы файла и строк
	UploadedBy    int64
	UploadedName  string
	CreatedAt     time.Time
	CommittedAt   *time.Time
}

const importSelect = `SELECT i.id, i.status, i.mode, i.owner_client_id, cl.name, i.topic_id, t.name, i.software_id, s.short_name,
       i.version_from_id, i.version_to_id, i.file_name, i.file_path, i.file_size, i.file_sha256,
       i.created_cnt, i.updated_cnt, i.skipped_cnt, i.error_cnt, i.report, i.uploaded_by, u.full_name, i.created_at, i.committed_at
FROM imports i
LEFT JOIN topics t ON t.id = i.topic_id
JOIN users u ON u.id = i.uploaded_by
LEFT JOIN clients cl ON cl.id = i.owner_client_id
LEFT JOIN software s ON s.id = i.software_id`

func scanImport(row pgx.Row) (Import, error) {
	var i Import
	err := row.Scan(&i.ID, &i.Status, &i.Mode, &i.OwnerClientID, &i.OwnerName, &i.TopicID, &i.TopicName, &i.SoftwareID, &i.SoftwareName,
		&i.VersionFromID, &i.VersionToID, &i.FileName, &i.FilePath, &i.FileSize, &i.FileSHA256,
		&i.Created, &i.Updated, &i.Skipped, &i.Errors, &i.Report, &i.UploadedBy, &i.UploadedName, &i.CreatedAt, &i.CommittedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// InsertImport заводит запись импорта в состоянии preview.
func InsertImport(ctx context.Context, q db.DBTX, i Import) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO imports (mode, owner_client_id, topic_id, software_id, version_from_id, version_to_id,
    file_name, file_path, file_size, file_sha256, uploaded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
		i.Mode, i.OwnerClientID, i.TopicID, i.SoftwareID, i.VersionFromID, i.VersionToID,
		i.FileName, i.FilePath, i.FileSize, i.FileSHA256, i.UploadedBy).Scan(&id)
	return id, err
}

// GetImport — запись журнала.
func GetImport(ctx context.Context, q db.DBTX, id int64) (Import, error) {
	return scanImport(q.QueryRow(ctx, importSelect+` WHERE i.id = $1`, id))
}

// LockImport блокирует запись до конца транзакции: два «Загрузить» подряд не выполнятся оба.
func LockImport(ctx context.Context, q db.DBTX, id int64) error {
	var got int64
	err := q.QueryRow(ctx, `SELECT id FROM imports WHERE id = $1 FOR UPDATE`, id).Scan(&got)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// SavePreview записывает итог предпросмотра: число строк по действиям и отчёт.
func SavePreview(ctx context.Context, q db.DBTX, id int64, created, updated, skipped, errs int, report []byte) error {
	_, err := q.Exec(ctx, `UPDATE imports SET created_cnt = $2, updated_cnt = $3, skipped_cnt = $4, error_cnt = $5, report = $6
WHERE id = $1 AND status = 'preview'`, id, created, updated, skipped, errs, report)
	return err
}

// CommitImport закрывает импорт после сохранения вопросов.
func CommitImport(ctx context.Context, q db.DBTX, id int64, created, updated, skipped, errs int, report []byte, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE imports SET status = 'committed', created_cnt = $2, updated_cnt = $3, skipped_cnt = $4, error_cnt = $5,
    report = $6, committed_at = $7, file_path = NULL WHERE id = $1`, id, created, updated, skipped, errs, report, now)
	return err
}

// ImportFilter — отбор журнала; UploadedBy ограничивает областью видимости.
type ImportFilter struct {
	UploadedBy *int64
	Limit      int
	Offset     int
}

// ListImports — журнал по убыванию времени (FR-IMP-7).
func ListImports(ctx context.Context, q db.DBTX, f ImportFilter) ([]Import, int, error) {
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM imports WHERE ($1::bigint IS NULL OR uploaded_by = $1)`, f.UploadedBy).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, importSelect+` WHERE ($1::bigint IS NULL OR i.uploaded_by = $1)
ORDER BY i.created_at DESC, i.id DESC LIMIT $2 OFFSET $3`, f.UploadedBy, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Import, error) { return scanImport(r) })
	return list, total, err
}

// ExpirePreviews удаляет предпросмотры, которые так и не загрузили (в журнале остаются только
// загруженные импорты), и возвращает имена их файлов для удаления с диска.
func ExpirePreviews(ctx context.Context, q db.DBTX, before time.Time) ([]string, error) {
	rows, err := q.Query(ctx, `DELETE FROM imports WHERE status = 'preview' AND created_at < $1 RETURNING file_path`, before)
	if err != nil {
		return nil, err
	}
	paths, err := pgx.CollectRows(rows, pgx.RowTo[*string])
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out, err
}

// SetQuestionImport помечает вопрос как созданный импортом (questions.import_id).
func SetQuestionImport(ctx context.Context, q db.DBTX, questionID, importID int64) error {
	_, err := q.Exec(ctx, `UPDATE questions SET import_id = $2 WHERE id = $1`, questionID, importID)
	return err
}
