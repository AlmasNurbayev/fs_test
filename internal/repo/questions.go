package repo

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Option — вариант ответа; порядок задаётся положением в списке. Заполнен хотя бы один из
// языков (FR-LANG-1).
type Option struct {
	Text      *string
	TextKK    *string
	IsCorrect bool
}

// QuestionContent — то, что задаёт автор вопроса (FR-Q-1).
type QuestionContent struct {
	Type          string
	Text          *string // язык есть у вопроса и всех вариантов или ни у чего (FR-LANG-2)
	Weight        float64
	Difficulty    *int
	Explanation   *string
	TextKK        *string
	ExplanationKK *string // пояснения на двух языках независимы
	SoftwareID    *int64
	VersionFromID *int64
	VersionToID   *int64
	Options       []Option
	ImageIDs      []int64 // картинки по порядку (FR-IMG-1)
}

// VersionRef — номера версии ПО в диапазоне применимости (FR-Q-11).
type VersionRef struct {
	Major, Minor, Release int
}

// Question — вопрос банка. Владелец — тот же, что у темы (FR-OWN-1).
type Question struct {
	ID            int64
	TopicID       int64
	TopicName     string
	OwnerClientID *int64
	OwnerName     *string
	QuestionContent
	SoftwareShortName *string
	VersionFrom       *VersionRef
	VersionTo         *VersionRef
	IsActive          bool
	// FirstUsedAt — старт первой попытки с этим вопросом; nil — вопрос не использован (FR-Q-7).
	FirstUsedAt      *time.Time
	OptionsCount     int
	ImagesCount      int
	Images           []Image // только в GetQuestion
	SourceQuestionID *int64  // из какого вопроса сделана копия (решение 74)
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

const questionSelect = `SELECT q.id, q.topic_id, t.name, q.owner_client_id, cl.name,
       q.type, q.text, q.weight, q.difficulty, q.explanation, q.text_kk, q.explanation_kk, q.software_id, q.version_from_id, q.version_to_id,
       s.short_name, vf.major, vf.minor, vf.release, vt.major, vt.minor, vt.release,
       q.is_active,
       (SELECT a.started_at FROM attempts a
         WHERE a.id = (SELECT min(aq.attempt_id) FROM attempt_questions aq WHERE aq.question_id = q.id)),
       (SELECT count(*) FROM answer_options o WHERE o.question_id = q.id),
       (SELECT count(*) FROM question_images qi WHERE qi.question_id = q.id), q.source_question_id, q.created_at, q.updated_at
FROM questions q
JOIN topics t ON t.id = q.topic_id
LEFT JOIN clients cl ON cl.id = q.owner_client_id
LEFT JOIN software s ON s.id = q.software_id
LEFT JOIN software_versions vf ON vf.id = q.version_from_id
LEFT JOIN software_versions vt ON vt.id = q.version_to_id`

func scanQuestion(row pgx.Row) (Question, error) {
	var (
		q        Question
		from, to [3]*int
	)
	err := row.Scan(&q.ID, &q.TopicID, &q.TopicName, &q.OwnerClientID, &q.OwnerName,
		&q.Type, &q.Text, &q.Weight, &q.Difficulty, &q.Explanation, &q.TextKK, &q.ExplanationKK, &q.SoftwareID, &q.VersionFromID, &q.VersionToID,
		&q.SoftwareShortName, &from[0], &from[1], &from[2], &to[0], &to[1], &to[2],
		&q.IsActive, &q.FirstUsedAt, &q.OptionsCount, &q.ImagesCount, &q.SourceQuestionID, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, ErrNotFound
	}
	version := func(v [3]*int) *VersionRef {
		if v[0] == nil || v[1] == nil || v[2] == nil {
			return nil
		}
		return &VersionRef{Major: *v[0], Minor: *v[1], Release: *v[2]}
	}
	q.VersionFrom, q.VersionTo = version(from), version(to)
	return q, err
}

// GetQuestion — вопрос с вариантами и картинками по порядку.
func GetQuestion(ctx context.Context, q db.DBTX, id int64) (Question, error) {
	question, err := scanQuestion(q.QueryRow(ctx, questionSelect+` WHERE q.id = $1`, id))
	if err != nil {
		return question, err
	}
	rows, err := q.Query(ctx, `SELECT text, text_kk, is_correct FROM answer_options WHERE question_id = $1 ORDER BY position`, id)
	if err != nil {
		return question, err
	}
	question.Options, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Option, error) {
		var o Option
		err := r.Scan(&o.Text, &o.TextKK, &o.IsCorrect)
		return o, err
	})
	if err != nil {
		return question, err
	}
	if question.Images, err = QuestionImages(ctx, q, id); err != nil {
		return question, err
	}
	for _, img := range question.Images {
		question.ImageIDs = append(question.ImageIDs, img.ID)
	}
	return question, nil
}

// QuestionSorts — допустимые поля сортировки списка вопросов (NFR-P-5).
var QuestionSorts = map[string]string{
	"id":         "q.id",
	"updated_at": "q.updated_at",
}

// QuestionFilter — фильтры списка вопросов (FR-Q-5). Нулевые значения не фильтруют.
type QuestionFilter struct {
	ByOwner       bool // только вопросы владельца OwnerClientID (nil — библиотека)
	OwnerClientID *int64
	Scoped        bool // область видимости: только библиотека и клиенты ScopeClients (FR-ROLE-2)
	ScopeClients  []int64
	TopicID       int64
	Subtopics     bool // вместе с подтемами темы TopicID
	Type          string
	Difficulty    *int // 0 — сложность не задана
	IsActive      *bool
	Used          *bool // попадал ли в попытки
	HasImage      *bool
	Languages     string // языки вопроса: both, ru или kk — только этот (FR-LANG-3)
	Search        string
	ForClient     int64 // могут попасть в тестирования клиента: библиотека и его материал (FR-Q-10)
	Excluded      *bool // вместе с ForClient: отключены ли для него
	Sort          Sort
	Page          Page
}

// prefixQuery переводит строку поиска в tsquery: все слова обязательны и ищутся по началу,
// чтобы «отпуск» находил и «отпускные». Слова берутся в кавычки, а кавычки и обратные косые из
// них убираются, поэтому операторы tsquery из ввода не исполняются.
func prefixQuery(s string) string {
	var terms []string
	for _, w := range strings.Fields(strings.NewReplacer(`'`, " ", `\`, " ").Replace(s)) {
		terms = append(terms, "'"+w+"':*")
	}
	return strings.Join(terms, " & ")
}

// ListQuestions — страница вопросов (без вариантов) и общее число подходящих.
func ListQuestions(ctx context.Context, q db.DBTX, f QuestionFilter) ([]Question, int, error) {
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if f.ByOwner {
		where = append(where, "q.owner_key = coalesce("+arg(f.OwnerClientID)+"::bigint, 0)")
	}
	if f.Scoped {
		where = append(where, "(q.owner_client_id IS NULL OR q.owner_client_id = ANY("+arg(f.ScopeClients)+"::bigint[]))")
	}
	if f.ForClient != 0 {
		n := arg(f.ForClient)
		where = append(where, "(q.owner_client_id IS NULL OR q.owner_client_id = "+n+")")
		if f.Excluded != nil {
			where = append(where, "EXISTS (SELECT 1 FROM client_question_exclusions e WHERE e.client_id = "+n+
				" AND e.question_id = q.id) = "+arg(*f.Excluded))
		}
	}
	switch {
	case f.TopicID != 0 && f.Subtopics:
		where = append(where, `q.topic_id IN (
    WITH RECURSIVE branch AS (
        SELECT id FROM topics WHERE id = `+arg(f.TopicID)+`
        UNION ALL SELECT t.id FROM topics t JOIN branch b ON t.parent_id = b.id)
    SELECT id FROM branch)`)
	case f.TopicID != 0:
		where = append(where, "q.topic_id = "+arg(f.TopicID))
	}
	if f.Type != "" {
		where = append(where, "q.type = "+arg(f.Type))
	}
	if f.Difficulty != nil {
		where = append(where, "coalesce(q.difficulty, 0) = "+arg(*f.Difficulty))
	}
	if f.IsActive != nil {
		where = append(where, "q.is_active = "+arg(*f.IsActive))
	}
	if f.Used != nil {
		where = append(where, "EXISTS (SELECT 1 FROM attempt_questions aq WHERE aq.question_id = q.id) = "+arg(*f.Used))
	}
	if f.HasImage != nil {
		where = append(where, "EXISTS (SELECT 1 FROM question_images qi WHERE qi.question_id = q.id) = "+arg(*f.HasImage))
	}
	switch f.Languages {
	case LanguagesBoth:
		where = append(where, "q.text IS NOT NULL AND q.text_kk IS NOT NULL")
	case string(LangRU):
		where = append(where, "q.text_kk IS NULL")
	case string(LangKK):
		where = append(where, "q.text IS NULL")
	}
	if strings.TrimSpace(f.Search) != "" {
		n := arg(prefixQuery(f.Search))
		where = append(where, "q.search @@ (to_tsquery('russian', "+n+") || to_tsquery('simple', "+n+"))")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM questions q`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := questionSelect + cond + ` ORDER BY ` + f.Sort.SQL(QuestionSorts, "id") + `, q.id LIMIT ` + arg(f.Page.Limit) + ` OFFSET ` + arg(f.Page.Offset)
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Question, error) { return scanQuestion(r) })
	return list, total, err
}

// QuestionState — то, что нужно массовым действиям.
type QuestionState struct {
	ID            int64
	OwnerClientID *int64
	Used          bool
	InTest        bool // есть в наборе какого-то тестирования: не удаляется (FR-T-9)
}

// LockQuestions блокирует строки вопросов до конца транзакции; отсутствующих в ответе нет.
//
// Блокировка и чтение признаков — два запроса (FR-Q-7, DB_SCHEMA.md, разд. 3.4). Запрос,
// дождавшийся блокировки, видит другие таблицы на момент своего начала: если бы EXISTS по
// attempt_questions стоял рядом с FOR UPDATE, старт попытки, державший FOR SHARE, остался бы
// для него невидимым и использованный вопрос считался бы свободным. Второй запрос READ
// COMMITTED берёт новый снимок и видит всё, что зафиксировано до получения блокировки.
func LockQuestions(ctx context.Context, q db.DBTX, ids []int64) ([]QuestionState, error) {
	if _, err := q.Exec(ctx, `SELECT id FROM questions WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT id, owner_client_id,
    EXISTS (SELECT 1 FROM attempt_questions aq WHERE aq.question_id = questions.id),
    EXISTS (SELECT 1 FROM test_questions tq WHERE tq.question_id = questions.id)
FROM questions WHERE id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[QuestionState])
}

// MoveQuestions переносит вопросы в тему того же владельца; возвращает число перенесённых.
func MoveQuestions(ctx context.Context, q db.DBTX, ids []int64, topicID int64, now time.Time) (int, error) {
	tag, err := q.Exec(ctx, `UPDATE questions SET topic_id = $2, updated_at = $3 WHERE id = ANY($1) AND topic_id <> $2`,
		ids, topicID, now)
	return int(tag.RowsAffected()), err
}

// DeactivateQuestions отключает вопросы; возвращает число отключённых.
func DeactivateQuestions(ctx context.Context, q db.DBTX, ids []int64, now time.Time) ([]int64, error) {
	rows, err := q.Query(ctx, `UPDATE questions SET is_active = false, updated_at = $2 WHERE id = ANY($1) AND is_active RETURNING id`,
		ids, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// CreateQuestion добавляет вопрос (без вариантов) и возвращает его ID.
func CreateQuestion(ctx context.Context, q db.DBTX, topicID int64, owner *int64, c QuestionContent, active bool, by int64) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO questions
    (topic_id, owner_client_id, type, text, weight, difficulty, explanation, software_id, version_from_id, version_to_id,
     is_active, created_by, text_kk, explanation_kk)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id`,
		topicID, owner, c.Type, c.Text, c.Weight, c.Difficulty, c.Explanation, c.SoftwareID, c.VersionFromID, c.VersionToID,
		active, by, c.TextKK, c.ExplanationKK).Scan(&id)
	return id, err
}

// LockQuestion блокирует строку вопроса до конца транзакции (FOR UPDATE). Правка вопроса
// начинается с неё: пока идёт старт попытки с этим вопросом (он держит FOR SHARE), она ждёт,
// а после — видит попытки в QuestionUsed (FR-Q-7, DB_SCHEMA.md, разд. 3.4).
func LockQuestion(ctx context.Context, q db.DBTX, id int64) error {
	var got int64
	err := q.QueryRow(ctx, `SELECT id FROM questions WHERE id = $1 FOR UPDATE`, id).Scan(&got)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// QuestionUsed — вопрос использован, если на него ссылается хотя бы одна строка попытки
// (FR-Q-7). Отметки в самом вопросе нет: факт хранится там, где он возникает.
func QuestionUsed(ctx context.Context, q db.DBTX, id int64) (bool, error) {
	var used bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attempt_questions WHERE question_id = $1)`, id).Scan(&used)
	return used, err
}

// ReplaceOptions заменяет варианты вопроса. Вызывается только для неиспользованного
// вопроса, после LockQuestion и QuestionUsed в той же транзакции.
func ReplaceOptions(ctx context.Context, q db.DBTX, questionID int64, options []Option) error {
	if _, err := q.Exec(ctx, `DELETE FROM answer_options WHERE question_id = $1`, questionID); err != nil {
		return err
	}
	for i, o := range options {
		if _, err := q.Exec(ctx,
			`INSERT INTO answer_options (question_id, position, text, text_kk, is_correct) VALUES ($1, $2, $3, $4, $5)`,
			questionID, i+1, o.Text, o.TextKK, o.IsCorrect); err != nil {
			return err
		}
	}
	return nil
}

// UpdateUnusedQuestion меняет вопрос целиком. Вызывается после LockQuestion и QuestionUsed
// (DB_SCHEMA.md, разд. 3.4); false — строки нет.
func UpdateUnusedQuestion(ctx context.Context, q db.DBTX, id, topicID int64, c QuestionContent, active bool, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE questions SET topic_id = $2, type = $3, text = $4, weight = $5, difficulty = $6,
    explanation = $7, software_id = $8, version_from_id = $9, version_to_id = $10, is_active = $11, updated_at = $12,
    text_kk = $13, explanation_kk = $14
WHERE id = $1`,
		id, topicID, c.Type, c.Text, c.Weight, c.Difficulty, c.Explanation, c.SoftwareID, c.VersionFromID, c.VersionToID,
		active, now, c.TextKK, c.ExplanationKK)
	return err == nil && tag.RowsAffected() == 1, err
}

// UpdateUsedQuestion меняет то, что разрешено у использованного вопроса: тему того же
// владельца, «версию по» и активность (DB_SCHEMA.md, разд. 3.4).
func UpdateUsedQuestion(ctx context.Context, q db.DBTX, id, topicID int64, versionTo *int64, active bool, now time.Time) error {
	tag, err := q.Exec(ctx,
		`UPDATE questions SET topic_id = $2, version_to_id = $3, is_active = $4, updated_at = $5 WHERE id = $1`,
		id, topicID, versionTo, active, now)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Lang — язык содержимого вопроса (4.3.2).
type Lang string

const (
	LangRU Lang = "ru"
	LangKK Lang = "kk"
	// LanguagesBoth — фильтр списка: вопросы на обоих языках.
	LanguagesBoth = "both"
)

// addSQL — запросы добавления языка; имена колонок берутся только отсюда.
var addSQL = map[Lang]struct{ question, option, explanation string }{
	LangRU: {
		question:    `UPDATE questions SET text = $2 WHERE id = $1 AND text IS NULL`,
		option:      `UPDATE answer_options SET text = $3 WHERE question_id = $1 AND position = $2 AND text IS NULL`,
		explanation: `UPDATE questions SET explanation = $2 WHERE id = $1 AND explanation IS NULL`,
	},
	LangKK: {
		question:    `UPDATE questions SET text_kk = $2 WHERE id = $1 AND text_kk IS NULL`,
		option:      `UPDATE answer_options SET text_kk = $3 WHERE question_id = $1 AND position = $2 AND text_kk IS NULL`,
		explanation: `UPDATE questions SET explanation_kk = $2 WHERE id = $1 AND explanation_kk IS NULL`,
	},
}

// AddLanguage дописывает вопросу и его вариантам отсутствовавший язык — так он появляется у
// использованного вопроса (FR-LANG-4). Пустота проверяется в самом UPDATE: false — язык уже
// есть. Порядок options — как в GetQuestion.
func AddLanguage(ctx context.Context, q db.DBTX, id int64, lang Lang, text string, options []*string) (bool, error) {
	tag, err := q.Exec(ctx, addSQL[lang].question, id, text)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	for i, o := range options {
		if _, err := q.Exec(ctx, addSQL[lang].option, id, i+1, o); err != nil {
			return false, err
		}
	}
	return true, nil
}

// AddExplanation дописывает отсутствовавшее пояснение на языке lang (FR-LANG-4); false —
// пояснение уже есть.
func AddExplanation(ctx context.Context, q db.DBTX, id int64, lang Lang, explanation string) (bool, error) {
	tag, err := q.Exec(ctx, addSQL[lang].explanation, id, explanation)
	return err == nil && tag.RowsAffected() == 1, err
}

// DeleteUnusedQuestions удаляет вопросы, не попадавшие в попытки, вместе с отключениями для
// клиентов; копии этих вопросов теряют ссылку на них. Вызывается после блокировки строк
// (LockQuestion, LockQuestions): иначе идущий старт попытки не виден и удаление упрётся во
// внешний ключ attempt_questions. Возвращает число удалённых: если оно меньше числа ids,
// транзакцию нужно откатить — отключения и ссылки копий уже изменены. Варианты и привязки картинок удаляются каскадом,
// а сами картинки — если больше нигде не прикреплены.
func DeleteUnusedQuestions(ctx context.Context, q db.DBTX, ids []int64) (int, error) {
	if _, err := q.Exec(ctx, `DELETE FROM client_question_exclusions WHERE question_id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	if _, err := q.Exec(ctx, `UPDATE questions SET source_question_id = NULL, updated_at = now() WHERE source_question_id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	rows, err := q.Query(ctx, `SELECT DISTINCT image_id FROM question_images WHERE question_id = ANY($1)`, ids)
	if err != nil {
		return 0, err
	}
	images, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, `DELETE FROM questions WHERE id = ANY($1)
    AND NOT EXISTS (SELECT 1 FROM attempt_questions aq WHERE aq.question_id = questions.id)`, ids)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), DeleteOrphanImages(ctx, q, images)
}

// CloneQuestion копирует вопрос с вариантами, переводом и картинками в ту же тему
// («создать на основе», FR-Q-7). Копия активна (решение 73).
func CloneQuestion(ctx context.Context, q db.DBTX, id, by int64) (int64, error) {
	var newID int64
	err := q.QueryRow(ctx, `INSERT INTO questions
    (topic_id, owner_client_id, software_id, version_from_id, version_to_id, type, text, text_kk, weight, difficulty,
     explanation, explanation_kk, no_shuffle, is_active, created_by, source_question_id)
SELECT topic_id, owner_client_id, software_id, version_from_id, version_to_id, type, text, text_kk, weight, difficulty,
       explanation, explanation_kk, no_shuffle, true, $2, id
FROM questions WHERE id = $1 RETURNING id`, id, by).Scan(&newID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	for _, sql := range []string{
		`INSERT INTO answer_options (question_id, position, text, text_kk, is_correct)
		 SELECT $2, position, text, text_kk, is_correct FROM answer_options WHERE question_id = $1`,
		`INSERT INTO question_images (question_id, image_id, owner_key, position)
		 SELECT $2, image_id, owner_key, position FROM question_images WHERE question_id = $1`,
	} {
		if _, err := q.Exec(ctx, sql, id, newID); err != nil {
			return 0, err
		}
	}
	return newID, nil
}

// ExportQuestion — вопрос темы для выгрузки (FR-IMP-9): содержимое, варианты и картинки.
type ExportQuestion struct {
	ID       int64
	IsActive bool
	QuestionContent
	Images []Image
}

// ExportQuestions — вопросы темы без подтем по возрастанию ID с вариантами и картинками
// (три запроса на всю тему, а не по запросу на вопрос).
func ExportQuestions(ctx context.Context, q db.DBTX, topicID int64) ([]ExportQuestion, error) {
	rows, err := q.Query(ctx, `SELECT id, is_active, type, text, text_kk, weight, difficulty, explanation, explanation_kk
FROM questions WHERE topic_id = $1 ORDER BY id`, topicID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ExportQuestion, error) {
		var e ExportQuestion
		err := r.Scan(&e.ID, &e.IsActive, &e.Type, &e.Text, &e.TextKK, &e.Weight, &e.Difficulty, &e.Explanation, &e.ExplanationKK)
		return e, err
	})
	if err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]int64, len(out))
	at := make(map[int64]int, len(out))
	for i, e := range out {
		ids[i], at[e.ID] = e.ID, i
	}
	rows, err = q.Query(ctx, `SELECT question_id, text, text_kk, is_correct FROM answer_options
WHERE question_id = ANY($1) ORDER BY question_id, position`, ids)
	if err != nil {
		return nil, err
	}
	var qid int64
	var o Option
	if _, err := pgx.ForEachRow(rows, []any{&qid, &o.Text, &o.TextKK, &o.IsCorrect}, func() error {
		e := &out[at[qid]]
		e.Options = append(e.Options, o)
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT qi.question_id, i.id, i.owner_client_id, i.mime, i.size_bytes, i.width, i.height, i.sha256
FROM question_images qi JOIN images i ON i.id = qi.image_id
WHERE qi.question_id = ANY($1) ORDER BY qi.question_id, qi.position`, ids)
	if err != nil {
		return nil, err
	}
	var img Image
	if _, err := pgx.ForEachRow(rows, []any{&qid, &img.ID, &img.OwnerClientID, &img.Mime, &img.SizeBytes, &img.Width, &img.Height, &img.SHA256}, func() error {
		e := &out[at[qid]]
		e.Images = append(e.Images, img)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}
