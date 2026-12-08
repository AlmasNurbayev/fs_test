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
