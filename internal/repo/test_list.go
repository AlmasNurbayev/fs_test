package repo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// ListQuestion — вопрос набора и то, будет ли он выдан (FR-T-9).
type ListQuestion struct {
	ID            int64
	Text          *string
	TextKK        *string
	TopicName     string
	OwnerClientID *int64
	// Problem — почему вопрос не выдаётся; nil — подходит: inactive, excluded (отключён для
	// клиента), topic_archived, version (не та версия ПО).
	Problem *string
}

// ListPool — вопросы набора в его порядке с теми же условиями выдачи, что и у правил по темам
// (FR-T-2, DB_SCHEMA.md, разд. 5). Отсутствующих в банке в ответе нет.
func ListPool(ctx context.Context, q db.DBTX, clientID int64, versionID *int64, ids []int64) ([]ListQuestion, error) {
	rows, err := q.Query(ctx, `SELECT q.id, q.text, q.text_kk, tp.name, q.owner_client_id,
    CASE
        WHEN NOT q.is_active THEN 'inactive'
        WHEN EXISTS (SELECT 1 FROM client_question_exclusions e WHERE e.client_id = $2 AND e.question_id = q.id) THEN 'excluded'
        WHEN NOT (`+topicActive("q.topic_id")+`) THEN 'topic_archived'
        WHEN $3::bigint IS NOT NULL AND q.software_id IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM software_versions tv
            WHERE tv.id = $3 AND tv.software_id = q.software_id
              AND vf.sort_key <= tv.sort_key AND (vt.id IS NULL OR vt.sort_key >= tv.sort_key)) THEN 'version'
    END
FROM unnest($1::bigint[]) WITH ORDINALITY AS l(id, idx)
JOIN questions q ON q.id = l.id
JOIN topics tp ON tp.id = q.topic_id
LEFT JOIN software_versions vf ON vf.id = q.version_from_id
LEFT JOIN software_versions vt ON vt.id = q.version_to_id
ORDER BY l.idx`, ids, clientID, versionID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ListQuestion])
}

// TestQuestionIDs — набор вопросов тестирования по порядку.
func TestQuestionIDs(ctx context.Context, q db.DBTX, testID int64) ([]int64, error) {
	rows, err := q.Query(ctx, `SELECT question_id FROM test_questions WHERE test_id = $1 ORDER BY position`, testID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// ReplaceTestQuestions заменяет набор вопросов тестирования; владелец берётся у вопроса, а
// допустим ли он, проверяет и база (test_questions_owner_allowed_ck, FR-OWN-2).
func ReplaceTestQuestions(ctx context.Context, q db.DBTX, testID, clientID int64, ids []int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM test_questions WHERE test_id = $1`, testID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := q.Exec(ctx, `INSERT INTO test_questions (test_id, client_id, question_id, owner_key, position)
SELECT $1, $2, q.id, q.owner_key, l.idx
FROM unnest($3::bigint[]) WITH ORDINALITY AS l(id, idx) JOIN questions q ON q.id = l.id`, testID, clientID, ids)
	return err
}
