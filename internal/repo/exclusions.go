package repo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// SetExclusion отключает вопрос для клиента или включает обратно (FR-Q-10); false — так уже было.
func SetExclusion(ctx context.Context, q db.DBTX, clientID, questionID, by int64, excluded bool) (bool, error) {
	if !excluded {
		tag, err := q.Exec(ctx, `DELETE FROM client_question_exclusions WHERE client_id = $1 AND question_id = $2`,
			clientID, questionID)
		return err == nil && tag.RowsAffected() == 1, err
	}
	tag, err := q.Exec(ctx, `INSERT INTO client_question_exclusions (client_id, question_id, excluded_by)
VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, clientID, questionID, by)
	return err == nil && tag.RowsAffected() == 1, err
}

// ExcludedAmong — какие из вопросов отключены для клиента.
func ExcludedAmong(ctx context.Context, q db.DBTX, clientID int64, ids []int64) (map[int64]bool, error) {
	rows, err := q.Query(ctx, `SELECT question_id FROM client_question_exclusions WHERE client_id = $1 AND question_id = ANY($2)`,
		clientID, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	var id int64
	_, err = pgx.ForEachRow(rows, []any{&id}, func() error {
		out[id] = true
		return nil
	})
	return out, err
}

// PublishedUsing — опубликованные тестирования действующих проектов, в правила которых входят
// темы этих вопросов или в наборе которых они есть; clientID = 0 — всех клиентов.
func PublishedUsing(ctx context.Context, q db.DBTX, questionIDs []int64, clientID int64) ([]Test, error) {
	rows, err := q.Query(ctx, testSelect+testFrom+`
WHERE x.status = 'published' AND p.is_active AND ($2::bigint = 0 OR x.client_id = $2)
  AND (EXISTS (SELECT 1 FROM test_questions tq WHERE tq.test_id = x.id AND tq.question_id = ANY($1))
  OR EXISTS (
    WITH RECURSIVE up AS (
        SELECT t.id, t.parent_id, true AS own FROM topics t JOIN questions qq ON qq.topic_id = t.id
        WHERE qq.id = ANY($1) AND (qq.owner_client_id IS NULL OR qq.owner_client_id = x.client_id)
        UNION ALL SELECT t.id, t.parent_id, false FROM topics t JOIN up ON t.id = up.parent_id)
    SELECT 1 FROM test_rules r JOIN up ON up.id = r.topic_id
    WHERE r.test_id = x.id AND (up.own OR r.include_subtopics)))
ORDER BY cl.name, p.name, x.id`, questionIDs, clientID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Test, error) { return scanTest(r) })
}
