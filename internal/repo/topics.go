package repo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Topic — тема банка вопросов (FR-PT-1a): владелец — организатор (OwnerClientID == nil)
// или клиент. Количество вопросов — в самой теме, без подтем (FR-PT-3).
type Topic struct {
	ID              int64
	ParentID        *int64
	OwnerClientID   *int64
	OwnerName       *string
	Name            string
	NameKK          *string // казахское название, необязательно (решение 80)
	Description     *string
	IsActive        bool
	QuestionsTotal  int
	QuestionsActive int
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// TopicFields — изменяемые поля темы. Владелец не меняется (FR-OWN-1).
type TopicFields struct {
	ParentID    *int64
	Name        string
	NameKK      *string
	Description *string
}

// TopicRef — тема на пути от корня (хлебные крошки, проверка архива и циклов).
type TopicRef struct {
	ID       int64
	Name     string
	IsActive bool
}

// TopicVersionCount — сколько вопросов темы применимо к версии ПО (FR-PT-3, FR-Q-11).
type TopicVersionCount struct {
	SoftwareID        int64
	SoftwareShortName string
	VersionID         int64
	Major             int
	Minor             int
	Release           int
	Total             int
	Active            int
}

// topicSelect — колонки темы и число её вопросов; $2 — фильтр по ПО (NULL — все вопросы).
const topicSelect = `SELECT t.id, t.parent_id, t.owner_client_id, cl.name, t.name, t.name_kk, t.description, t.is_active,
       c.total, c.active, t.created_at, t.updated_at
FROM topics t
LEFT JOIN clients cl ON cl.id = t.owner_client_id
CROSS JOIN LATERAL (
    SELECT count(*) AS total, count(*) FILTER (WHERE q.is_active) AS active
    FROM questions q
    WHERE q.topic_id = t.id AND ($2::bigint IS NULL OR q.software_id = $2)
) c`

func scanTopic(row pgx.Row) (Topic, error) {
	var t Topic
	err := row.Scan(&t.ID, &t.ParentID, &t.OwnerClientID, &t.OwnerName, &t.Name, &t.NameKK, &t.Description, &t.IsActive,
		&t.QuestionsTotal, &t.QuestionsActive, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// GetTopic — тема по ID.
func GetTopic(ctx context.Context, q db.DBTX, id int64) (Topic, error) {
	return scanTopic(q.QueryRow(ctx, topicSelect+` WHERE t.id = $1`, id, nil))
}

// ListTopics — все темы владельца (ownerKey: 0 — библиотека, иначе ID клиента) для дерева.
// Тем у владельца — сотни, поэтому дерево отдаётся целиком, без страниц. softwareID — считать
// только вопросы этого ПО (фильтр FR-PT-2).
func ListTopics(ctx context.Context, q db.DBTX, ownerKey int64, softwareID *int64) ([]Topic, error) {
	rows, err := q.Query(ctx, topicSelect+` WHERE t.owner_key = $1 ORDER BY lower(t.name), t.id`, ownerKey, softwareID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Topic, error) { return scanTopic(r) })
}

// TopicPath — путь от корня до темы включительно. Ограничение глубины страхует от цикла,
// которого не допускает сервис.
func TopicPath(ctx context.Context, q db.DBTX, id int64) ([]TopicRef, error) {
	rows, err := q.Query(ctx, `WITH RECURSIVE up AS (
    SELECT id, parent_id, name, is_active, 0 AS depth FROM topics WHERE id = $1
    UNION ALL
    SELECT t.id, t.parent_id, t.name, t.is_active, up.depth + 1
    FROM topics t JOIN up ON t.id = up.parent_id
    WHERE up.depth < 1000
)
SELECT id, name, is_active FROM up ORDER BY depth DESC`, id)
	if err != nil {
		return nil, err
	}
	path, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (TopicRef, error) {
		var t TopicRef
		err := r.Scan(&t.ID, &t.Name, &t.IsActive)
		return t, err
	})
	if err == nil && len(path) == 0 {
		return nil, ErrNotFound
	}
	return path, err
}

// LockOwnerTopics блокирует все темы владельца до конца транзакции: переносы тем одного
// владельца выполняются по очереди, и два встречных переноса не создадут цикл.
func LockOwnerTopics(ctx context.Context, q db.DBTX, ownerKey int64) error {
	_, err := q.Exec(ctx, `SELECT id FROM topics WHERE owner_key = $1 ORDER BY id FOR UPDATE`, ownerKey)
	return err
}

// CreateTopic добавляет тему и возвращает её ID.
func CreateTopic(ctx context.Context, q db.DBTX, ownerClientID *int64, f TopicFields) (int64, error) {
	var id int64
	err := q.QueryRow(ctx,
		`INSERT INTO topics (owner_client_id, parent_id, name, description, name_kk) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		ownerClientID, f.ParentID, f.Name, f.Description, f.NameKK).Scan(&id)
	return id, err
}

// UpdateTopic меняет поля темы и её признак активности (только у самой темы, решение 72).
func UpdateTopic(ctx context.Context, q db.DBTX, id int64, f TopicFields, active bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE topics SET parent_id = $2, name = $3, description = $4, is_active = $5, updated_at = $6, name_kk = $7 WHERE id = $1`,
		id, f.ParentID, f.Name, f.Description, active, now, f.NameKK)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteTopic удаляет тему. Подтемы, вопросы, импорты и правила тестирований не дадут удалить
// её по внешнему ключу.
func DeleteTopic(ctx context.Context, q db.DBTX, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM topics WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// TopicVersionCounts — по каждой версии каждого ПО, к которому относятся вопросы темы,
// сколько вопросов темы к ней применимо (обе границы диапазона включительные, решение 71).
func TopicVersionCounts(ctx context.Context, q db.DBTX, topicID int64) ([]TopicVersionCount, error) {
	rows, err := q.Query(ctx, `SELECT s.id, s.short_name, v.id, v.major, v.minor, v.release, c.total, c.active
FROM software_versions v
JOIN software s ON s.id = v.software_id
CROSS JOIN LATERAL (
    SELECT count(*) AS total, count(*) FILTER (WHERE q.is_active) AS active
    FROM questions q
    JOIN software_versions vf ON vf.id = q.version_from_id
    LEFT JOIN software_versions vt ON vt.id = q.version_to_id
    WHERE q.topic_id = $1 AND q.software_id = v.software_id
      AND vf.sort_key <= v.sort_key AND (vt.id IS NULL OR vt.sort_key >= v.sort_key)
) c
WHERE v.software_id IN (SELECT software_id FROM questions WHERE topic_id = $1 AND software_id IS NOT NULL)
ORDER BY lower(s.short_name), s.id, v.sort_key`, topicID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TopicVersionCount, error) {
		var c TopicVersionCount
		err := r.Scan(&c.SoftwareID, &c.SoftwareShortName, &c.VersionID, &c.Major, &c.Minor, &c.Release, &c.Total, &c.Active)
		return c, err
	})
}

// TopicNoSoftwareCount — вопросы темы без ПО: они подходят к тестированию любой версии.
func TopicNoSoftwareCount(ctx context.Context, q db.DBTX, topicID int64) (total, active int, err error) {
	err = q.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE is_active)
FROM questions WHERE topic_id = $1 AND software_id IS NULL`, topicID).Scan(&total, &active)
	return total, active, err
}
