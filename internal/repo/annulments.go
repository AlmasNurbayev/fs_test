package repo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// AnnulTarget — попытка, которую аннулируют или возвращают, с клиентом для проверки области
// видимости.
type AnnulTarget struct {
	ID           int64
	AssignmentID int64
	ClientID     int64
	Status       string
	Annulled     bool
}

// LockAnnulTargets блокирует попытки по ID в порядке ID (без взаимных блокировок при
// одновременных запросах); несуществующие просто не попадают в ответ.
func LockAnnulTargets(ctx context.Context, tx pgx.Tx, ids []int64) ([]AnnulTarget, error) {
	rows, err := tx.Query(ctx, `SELECT t.id, t.assignment_id, a.client_id, t.status, t.annulled_at IS NOT NULL
FROM attempts t
JOIN assignments a ON a.id = t.assignment_id
WHERE t.id = ANY($1)
ORDER BY t.id
FOR NO KEY UPDATE OF t`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AnnulTarget, error) {
		var x AnnulTarget
		err := r.Scan(&x.ID, &x.AssignmentID, &x.ClientID, &x.Status, &x.Annulled)
		return x, err
	})
}

// Annulment — изменение аннулирования: action annul или restore (FR-AN-1, FR-AN-2).
type Annulment struct {
	IDs    []int64
	Action string
	Reason string
	UserID int64
	Now    time.Time
}

// ApplyAnnulment аннулирует попытки или снимает аннулирование, пишет историю
// (attempt_annulments, только добавление) и отзывает или возвращает их сертификаты (FR-RE-6).
func ApplyAnnulment(ctx context.Context, tx pgx.Tx, a Annulment) error {
	var err error
	if a.Action == "annul" {
		_, err = tx.Exec(ctx, `UPDATE attempts SET annulled_at = $2, annulled_by = $3, annul_reason = $4
WHERE id = ANY($1)`, a.IDs, a.Now, a.UserID, a.Reason)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE certificates SET revoked_at = $2
WHERE attempt_id = ANY($1) AND revoked_at IS NULL`, a.IDs, a.Now)
		}
	} else {
		_, err = tx.Exec(ctx, `UPDATE attempts SET annulled_at = NULL, annulled_by = NULL, annul_reason = NULL
WHERE id = ANY($1)`, a.IDs)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE certificates SET revoked_at = NULL WHERE attempt_id = ANY($1)`, a.IDs)
		}
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO attempt_annulments (attempt_id, action, reason, user_id, created_at)
SELECT id, $2, $3, $4, $5 FROM unnest($1::bigint[]) AS id`, a.IDs, a.Action, a.Reason, a.UserID, a.Now)
	return err
}

// AnnulmentRow — запись истории аннулирования попытки.
type AnnulmentRow struct {
	Action   string
	Reason   string
	UserName string
	At       time.Time
}

// AnnulmentHistory — история аннулирования попытки, от старых к новым (FR-AN-2).
func AnnulmentHistory(ctx context.Context, q db.DBTX, attemptID int64) ([]AnnulmentRow, error) {
	rows, err := q.Query(ctx, `SELECT h.action, h.reason, u.full_name, h.created_at
FROM attempt_annulments h
JOIN users u ON u.id = h.user_id
WHERE h.attempt_id = $1
ORDER BY h.created_at, h.id`, attemptID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AnnulmentRow, error) {
		var x AnnulmentRow
		err := r.Scan(&x.Action, &x.Reason, &x.UserName, &x.At)
		return x, err
	})
}
