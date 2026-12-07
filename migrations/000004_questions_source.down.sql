-- Откат ссылки на исходный вопрос: сами копии остаются обычными вопросами.
DROP INDEX IF EXISTS questions_source_idx;
ALTER TABLE IF EXISTS questions DROP CONSTRAINT IF EXISTS questions_source_ck;
ALTER TABLE IF EXISTS questions DROP CONSTRAINT IF EXISTS questions_source_owner_fk;
ALTER TABLE IF EXISTS questions DROP COLUMN IF EXISTS source_question_id;
