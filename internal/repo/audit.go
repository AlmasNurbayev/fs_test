package repo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// AuditEntry — действие пользователя для журнала действий.
type AuditEntry struct {
	UserID   int64
	Action   string
	Entity   string
	EntityID int64
	Diff     map[string]any
}

// WriteAudit добавляет строку в audit_log (только добавление).
func WriteAudit(ctx context.Context, q db.DBTX, e AuditEntry) error {
	var diff []byte
	if e.Diff != nil {
		var err error
		if diff, err = json.Marshal(e.Diff); err != nil {
			return err
		}
	}
	_, err := q.Exec(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, diff) VALUES ($1, $2, $3, $4, $5)`,
		e.UserID, e.Action, e.Entity, e.EntityID, diff)
	return err
}

// WriteAuditBatch добавляет много строк одним запросом: импорт на тысячи вопросов не делает
// столько же обращений к базе (FR-AUD-1).
func WriteAuditBatch(ctx context.Context, q db.DBTX, entries []AuditEntry) error {
	if len(entries) == 0 {
		return nil
	}
	users := make([]int64, len(entries))
	actions := make([]string, len(entries))
	kinds := make([]string, len(entries))
	ids := make([]int64, len(entries))
	diffs := make([]*string, len(entries))
	for i, e := range entries {
		users[i], actions[i], kinds[i], ids[i] = e.UserID, e.Action, e.Entity, e.EntityID
		if e.Diff != nil {
			b, err := json.Marshal(e.Diff)
			if err != nil {
				return err
			}
			s := string(b)
			diffs[i] = &s
		}
	}
	_, err := q.Exec(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, diff)
SELECT u, a, e, i, d::jsonb FROM unnest($1::bigint[], $2::text[], $3::text[], $4::bigint[], $5::text[]) AS t(u, a, e, i, d)`,
		users, actions, kinds, ids, diffs)
	return err
}

// AuditRow — строка журнала действий с именем пользователя.
type AuditRow struct {
	ID       int64
	UserID   *int64
	UserName *string
	Action   string
	Diff     map[string]any
	At       time.Time
}

// ListAudit — журнал действий над одной сущностью, новые сверху.
func ListAudit(ctx context.Context, q db.DBTX, entity string, id int64, limit int) ([]AuditRow, error) {
	rows, err := q.Query(ctx, `SELECT a.id, a.user_id, u.full_name, a.action, a.diff, a.created_at
FROM audit_log a LEFT JOIN users u ON u.id = a.user_id
WHERE a.entity = $1 AND a.entity_id = $2
ORDER BY a.id DESC LIMIT $3`, entity, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AuditRow, error) {
		var a AuditRow
		var diff []byte
		if err := r.Scan(&a.ID, &a.UserID, &a.UserName, &a.Action, &diff, &a.At); err != nil {
			return a, err
		}
		if diff != nil {
			if err := json.Unmarshal(diff, &a.Diff); err != nil {
				return a, err
			}
		}
		return a, nil
	})
}
