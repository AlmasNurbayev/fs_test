-- Тестирования из набора вопросов при откате остаются без состава.
DROP TABLE IF EXISTS test_questions;
ALTER TABLE IF EXISTS tests DROP CONSTRAINT IF EXISTS tests_question_source_ck;
ALTER TABLE IF EXISTS tests DROP COLUMN IF EXISTS list_count;
ALTER TABLE IF EXISTS tests DROP COLUMN IF EXISTS question_source;
