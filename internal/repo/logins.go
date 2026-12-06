package repo

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// LoginLockedUntil — до какого момента закрыт вход с пары «логин + IP» (FR-AU-4); nil — открыт.
func LoginLockedUntil(ctx context.Context, q db.DBTX, login string, ip netip.Addr) (*time.Time, error) {
	var until *time.Time
	err := q.QueryRow(ctx, `SELECT locked_until FROM login_failures WHERE login = $1 AND ip = $2`,
		login, ip).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return until, err
}

// RegisterLoginFailure увеличивает счётчик неудач подряд и возвращает новое значение.
// Неудача старше window начинает счёт заново.
func RegisterLoginFailure(ctx context.Context, q db.DBTX, login string, ip netip.Addr, now time.Time, window time.Duration) (int, error) {
	var n int
	err := q.QueryRow(ctx, `
		INSERT INTO login_failures AS f (login, ip, failures, last_failed_at) VALUES ($1, $2, 1, $3)
		ON CONFLICT (login, ip) DO UPDATE SET
			failures = CASE WHEN f.last_failed_at < $4 THEN 1 ELSE f.failures + 1 END,
			last_failed_at = $3
		RETURNING failures`,
		login, ip, now, now.Add(-window)).Scan(&n)
	return n, err
}

// LockLogin закрывает вход с пары до until.
func LockLogin(ctx context.Context, q db.DBTX, login string, ip netip.Addr, until time.Time) error {
	_, err := q.Exec(ctx, `UPDATE login_failures SET locked_until = $3 WHERE login = $1 AND ip = $2`, login, ip, until)
	return err
}

// ClearLoginFailures обнуляет счётчик после успешного входа.
func ClearLoginFailures(ctx context.Context, q db.DBTX, login string, ip netip.Addr) error {
	_, err := q.Exec(ctx, `DELETE FROM login_failures WHERE login = $1 AND ip = $2`, login, ip)
	return err
}

// LoadSettings — все настройки системы (таблица settings).
func LoadSettings(ctx context.Context, q db.DBTX) (map[string]json.RawMessage, error) {
	rows, err := q.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var (
			k string
			v []byte
		)
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
