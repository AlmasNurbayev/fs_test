package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// OrganizerKey — ключ настройки с реквизитами и логотипом организатора (FR-RE-7).
const OrganizerKey = "organizer_requisites"

// GetSetting читает значение настройки в dst; forUpdate — блокировка строки до конца
// транзакции, чтобы параллельные изменения не затирали друг друга. Нет строки — ErrNotFound.
func GetSetting(ctx context.Context, q db.DBTX, key string, dst any, forUpdate bool) error {
	sql := `SELECT value FROM settings WHERE key = $1`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	var raw []byte
	if err := q.QueryRow(ctx, sql, key).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return json.Unmarshal(raw, dst)
}

// PutSetting записывает значение настройки.
func PutSetting(ctx context.Context, q db.DBTX, key string, value any, by int64, now time.Time) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO settings (key, value, updated_by, updated_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		key, raw, by, now)
	return err
}
