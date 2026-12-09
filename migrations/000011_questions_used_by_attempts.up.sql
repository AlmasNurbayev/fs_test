-- Использованность вопроса определяется по попыткам, а не по отметке в questions (FR-Q-7,
-- решение 101): вопрос использован, если на него ссылается хоть одна строка attempt_questions.
-- Старт попытки больше не пишет в questions, а только берёт общую блокировку строк (FOR SHARE).
--
-- Индекс (question_id, attempt_id) заменяет индекс по одному question_id: проверка «есть ли
-- попытки» и дата первой попытки (min(attempt_id)) читаются из индекса без обхода таблицы.
-- Он же обслуживает внешний ключ attempt_questions.question_id.
CREATE INDEX IF NOT EXISTS attempt_questions_question_attempt_idx ON attempt_questions (question_id, attempt_id);
DROP INDEX IF EXISTS attempt_questions_question_idx;

-- Отметка больше не нужна. Данные не теряются: прежние отметки совпадали со строками попыток,
-- потому что ставились в той же транзакции, что и вставка attempt_questions.
ALTER TABLE questions DROP COLUMN IF EXISTS first_used_at;
