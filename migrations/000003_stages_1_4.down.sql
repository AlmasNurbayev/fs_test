-- Откат 000003: разделы прежних миграций 000011–000003 в обратном порядке (решение 107).

-- ===== 000011_questions_used_by_attempts

-- Возврат отметки: восстанавливается из попыток (дата старта первой попытки с вопросом).
-- Повторный запуск безопасен и на базе без таблиц (NFR-M-2b), поэтому заполнение — в блоке DO.
ALTER TABLE IF EXISTS questions ADD COLUMN IF NOT EXISTS first_used_at timestamptz;
DO $$
BEGIN
    IF to_regclass('public.questions') IS NOT NULL AND to_regclass('public.attempt_questions') IS NOT NULL THEN
        UPDATE questions q SET first_used_at = s.first_at
        FROM (SELECT aq.question_id, min(a.started_at) AS first_at
              FROM attempt_questions aq JOIN attempts a ON a.id = aq.attempt_id
              GROUP BY aq.question_id) s
        WHERE q.id = s.question_id AND q.first_used_at IS NULL;
    END IF;
    IF to_regclass('public.attempt_questions') IS NOT NULL THEN
        CREATE INDEX IF NOT EXISTS attempt_questions_question_idx ON attempt_questions (question_id);
    END IF;
END $$;

DROP INDEX IF EXISTS attempt_questions_question_attempt_idx;

-- ===== 000010_access_link_token

ALTER TABLE IF EXISTS access_links DROP CONSTRAINT IF EXISTS access_links_revoked_token_ck;
ALTER TABLE IF EXISTS access_links DROP COLUMN IF EXISTS token;

-- ===== 000009_test_question_list

-- Тестирования из набора вопросов при откате остаются без состава.
DROP TABLE IF EXISTS test_questions;
ALTER TABLE IF EXISTS tests DROP CONSTRAINT IF EXISTS tests_question_source_ck;
ALTER TABLE IF EXISTS tests DROP COLUMN IF EXISTS list_count;
ALTER TABLE IF EXISTS tests DROP COLUMN IF EXISTS question_source;

-- ===== 000008_project_code_optional

-- Возврат обязательного кода: проектам без него код выдаётся по номеру.
DO $$
BEGIN
    IF to_regclass('projects') IS NOT NULL THEN
        UPDATE projects SET code = 'PRJ-' || id WHERE code IS NULL;
        ALTER TABLE projects ALTER COLUMN code SET NOT NULL;
    END IF;
END
$$;

-- ===== 000007_tests

-- Откат возможен, только пока у всех тестирований есть русское название:
--   SELECT id FROM tests WHERE name IS NULL;
-- Отмеченные языки тестирований при откате теряются.
DO $$
BEGIN
    IF to_regclass('settings') IS NOT NULL THEN
        DELETE FROM settings WHERE key = 'test_pool_reserve_ratio';
    END IF;
END $$;

ALTER TABLE IF EXISTS attempt_questions ADD COLUMN IF NOT EXISTS answer_lang text CHECK (answer_lang IN ('ru', 'kk'));
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = 'public' AND table_name = 'attempts' AND column_name = 'lang') THEN
        UPDATE attempt_questions q SET answer_lang = a.lang
        FROM attempts a WHERE a.id = q.attempt_id AND q.status = 'answered';
    END IF;
END $$;
ALTER TABLE IF EXISTS attempt_questions DROP CONSTRAINT IF EXISTS attempt_questions_answered_ck;
ALTER TABLE IF EXISTS attempt_questions ADD CONSTRAINT attempt_questions_answered_ck CHECK (
    status <> 'answered' OR (selected_option_ids IS NOT NULL AND answered_at IS NOT NULL AND answer_lang IS NOT NULL));
ALTER TABLE IF EXISTS attempts DROP COLUMN IF EXISTS lang;

ALTER TABLE IF EXISTS tests DROP CONSTRAINT IF EXISTS tests_lang_any_ck;
ALTER TABLE IF EXISTS tests DROP COLUMN IF EXISTS lang_ru;
ALTER TABLE IF EXISTS tests DROP COLUMN IF EXISTS lang_kk;
ALTER TABLE IF EXISTS tests DROP CONSTRAINT IF EXISTS tests_name_any_ck;
ALTER TABLE IF EXISTS tests ALTER COLUMN name SET NOT NULL;

-- ===== 000006_content_languages

-- Откат возможен, только пока у всех вопросов и вариантов есть русский текст, а казахское
-- пояснение — только у переведённых. Мешающие записи находит запрос:
--   SELECT id FROM questions
--   WHERE text IS NULL OR (explanation_kk IS NOT NULL AND text_kk IS NULL)
--   UNION
--   SELECT question_id FROM answer_options WHERE text IS NULL;
ALTER TABLE IF EXISTS questions DROP CONSTRAINT IF EXISTS questions_text_any_ck;
ALTER TABLE IF EXISTS questions ALTER COLUMN text SET NOT NULL;
ALTER TABLE IF EXISTS answer_options DROP CONSTRAINT IF EXISTS answer_options_text_any_ck;
ALTER TABLE IF EXISTS answer_options ALTER COLUMN text SET NOT NULL;

ALTER TABLE IF EXISTS questions DROP CONSTRAINT IF EXISTS questions_explanation_kk_ck;
ALTER TABLE IF EXISTS questions ADD CONSTRAINT questions_explanation_kk_ck CHECK (
    explanation_kk IS NULL OR (text_kk IS NOT NULL AND btrim(explanation_kk) <> ''));

ALTER TABLE IF EXISTS questions ALTER COLUMN search SET EXPRESSION AS (
    to_tsvector('russian', text) || to_tsvector('simple', coalesce(text_kk, '')));

-- Казахские названия тем при откате теряются.
ALTER TABLE IF EXISTS topics DROP COLUMN IF EXISTS name_kk;

-- ===== 000005_image_limits

-- Откат лимитов картинок: настройка стороны убирается, размер файла возвращается к 5 МБ, если
-- его не меняли. Повторный откат проходит и тогда, когда таблицы настроек уже нет.
DO $$
BEGIN
    IF to_regclass('settings') IS NOT NULL THEN
        DELETE FROM settings WHERE key = 'image_max_side';
        UPDATE settings SET value = '5242880', updated_at = now()
        WHERE key = 'image_max_bytes' AND value = '2097152' AND updated_by IS NULL;
    END IF;
END $$;

-- ===== 000004_questions_source

-- Откат ссылки на исходный вопрос: сами копии остаются обычными вопросами.
DROP INDEX IF EXISTS questions_source_idx;
ALTER TABLE IF EXISTS questions DROP CONSTRAINT IF EXISTS questions_source_ck;
ALTER TABLE IF EXISTS questions DROP CONSTRAINT IF EXISTS questions_source_owner_fk;
ALTER TABLE IF EXISTS questions DROP COLUMN IF EXISTS source_question_id;

-- ===== 000003_software_versions_release

-- Откат релиза в версиях ПО. Версии с ненулевым релизом (3.1.25) в прежней схеме не выразить,
-- поэтому они удаляются; версии с релизом 0 становятся прежними «3.1». Если на удаляемую версию
-- ссылаются вопросы или тесты, внешний ключ остановит откат — такие ссылки нужно сначала
-- перевести на версию с релизом 0. Найти их:
--   SELECT v.id, v.major, v.minor, v.release FROM software_versions v WHERE v.release > 0
--     AND (EXISTS (SELECT 1 FROM questions q WHERE v.id IN (q.version_from_id, q.version_to_id))
--       OR EXISTS (SELECT 1 FROM tests t WHERE t.software_version_id = v.id));
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'software_versions' AND column_name = 'release') THEN
        DELETE FROM software_versions WHERE release > 0;
    END IF;
END $$;

ALTER TABLE IF EXISTS software_versions DROP COLUMN IF EXISTS sort_key;
ALTER TABLE IF EXISTS software_versions DROP CONSTRAINT IF EXISTS software_versions_number_uq;
ALTER TABLE IF EXISTS software_versions DROP CONSTRAINT IF EXISTS software_versions_software_id_major_minor_key;
ALTER TABLE IF EXISTS software_versions ADD CONSTRAINT software_versions_software_id_major_minor_key UNIQUE (software_id, major, minor);
ALTER TABLE IF EXISTS software_versions DROP CONSTRAINT IF EXISTS software_versions_release_ck;
ALTER TABLE IF EXISTS software_versions DROP COLUMN IF EXISTS release;
ALTER TABLE IF EXISTS software_versions ADD COLUMN IF NOT EXISTS sort_key integer
    GENERATED ALWAYS AS (major * 10000 + minor) STORED;
