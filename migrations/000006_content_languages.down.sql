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
