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
