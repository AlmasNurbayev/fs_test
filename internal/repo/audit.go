package repo

import (
	"context"
	"encoding/json"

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
