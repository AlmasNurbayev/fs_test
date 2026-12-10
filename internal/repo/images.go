package repo

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Image — сведения о картинке (FR-IMG-1, FR-IMG-3). Содержимое хранится отдельно (PGBlobs).
type Image struct {
	ID            int64
	OwnerClientID *int64 // владелец; nil — библиотека организатора (FR-OWN-5)
	Mime          string
	SizeBytes     int
	Width         int
	Height        int
	SHA256        []byte
}

const imageSelect = `SELECT id, owner_client_id, mime, size_bytes, width, height, sha256 FROM images`

// InsertImage добавляет сведения о картинке. Один и тот же файл у одного владельца хранится
// один раз: тогда возвращается ID имеющейся записи и created = false. Между владельцами
// файлы не разделяются (FR-OWN-5).
func InsertImage(ctx context.Context, q db.DBTX, img Image, by int64) (id int64, created bool, err error) {
	err = q.QueryRow(ctx, `INSERT INTO images (owner_client_id, mime, size_bytes, width, height, sha256, uploaded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT ON CONSTRAINT images_owner_sha256_uq DO NOTHING RETURNING id`,
		img.OwnerClientID, img.Mime, img.SizeBytes, img.Width, img.Height, img.SHA256, by).Scan(&id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, err == nil, err
	}
	err = q.QueryRow(ctx, `SELECT id FROM images WHERE owner_key = coalesce($1::bigint, 0) AND sha256 = $2`,
		img.OwnerClientID, img.SHA256).Scan(&id)
	return id, false, err
}

// GetImage — сведения о картинке.
func GetImage(ctx context.Context, q db.DBTX, id int64) (Image, error) {
	var i Image
	err := q.QueryRow(ctx, imageSelect+` WHERE id = $1`, id).
		Scan(&i.ID, &i.OwnerClientID, &i.Mime, &i.SizeBytes, &i.Width, &i.Height, &i.SHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// ShareImages блокирует картинки от удаления до конца транзакции и возвращает найденные.
func ShareImages(ctx context.Context, q db.DBTX, ids []int64) ([]Image, error) {
	rows, err := q.Query(ctx, imageSelect+` WHERE id = ANY($1) ORDER BY id FOR SHARE`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Image])
}

// QuestionImages — картинки вопроса по порядку.
func QuestionImages(ctx context.Context, q db.DBTX, questionID int64) ([]Image, error) {
	rows, err := q.Query(ctx, `SELECT i.id, i.owner_client_id, i.mime, i.size_bytes, i.width, i.height, i.sha256
FROM question_images qi JOIN images i ON i.id = qi.image_id WHERE qi.question_id = $1 ORDER BY qi.position`, questionID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Image])
}

// ReplaceQuestionImages заменяет картинки вопроса; порядок — как в ids. Владелец картинки
// должен совпадать с владельцем вопроса, это проверяют внешние ключи (FR-OWN-5). Вызывается
// только для неиспользованного вопроса (FR-Q-7).
func ReplaceQuestionImages(ctx context.Context, q db.DBTX, questionID int64, owner *int64, ids []int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM question_images WHERE question_id = $1`, questionID); err != nil {
		return err
	}
	for i, imageID := range ids {
		if _, err := q.Exec(ctx, `INSERT INTO question_images (question_id, image_id, owner_key, position)
VALUES ($1, $2, coalesce($3::bigint, 0), $4)`, questionID, imageID, owner, i+1); err != nil {
			return err
		}
	}
	return nil
}

// DeleteOrphanImages удаляет из перечисленных те картинки, что не прикреплены ни к одному
// вопросу и не служат логотипом организатора (FR-RE-7); содержимое удаляется каскадом. Строки сначала блокируются, чтобы второй запрос
// увидел привязки, которые параллельная транзакция успела добавить.
func DeleteOrphanImages(ctx context.Context, q db.DBTX, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, `SELECT 1 FROM images WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `DELETE FROM images i WHERE i.id = ANY($1)
AND NOT EXISTS (SELECT 1 FROM question_images qi WHERE qi.image_id = i.id)
AND NOT EXISTS (SELECT 1 FROM settings s WHERE s.key = $2 AND s.value->'logo_image_id' = to_jsonb(i.id))`, ids, OrganizerKey)
	return err
}

// PGBlobs — содержимое картинок в PostgreSQL (решение 41). Удаляется каскадом вместе со
// сведениями о картинке. Миниатюр пока нет (FR-IMG-5), хранится только оригинал.
type PGBlobs struct{}

// Put сохраняет содержимое картинки.
func (PGBlobs) Put(ctx context.Context, q db.DBTX, imageID int64, data []byte) error {
	_, err := q.Exec(ctx, `INSERT INTO image_blobs (image_id, variant, data) VALUES ($1, 'original', $2)`, imageID, data)
	return err
}

// Get читает содержимое картинки.
func (PGBlobs) Get(ctx context.Context, q db.DBTX, imageID int64) ([]byte, error) {
	var data []byte
	err := q.QueryRow(ctx, `SELECT data FROM image_blobs WHERE image_id = $1 AND variant = 'original'`, imageID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return data, err
}
