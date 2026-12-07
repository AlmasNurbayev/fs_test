-- Ссылка копии «создать на основе» на исходный вопрос (FR-Q-7, решение 74). У накопленных
-- вопросов колонка пустая, поэтому миграция на стендах с данными безопасна; копии, сделанные
-- раньше, ссылки не получают.

ALTER TABLE questions ADD COLUMN IF NOT EXISTS source_question_id bigint;

-- Исходный вопрос — того же владельца, что и копия (FR-OWN-3). Действий ON DELETE нет: у ключа
-- с вычисляемым столбцом owner_key PostgreSQL не разрешает SET NULL, ссылку при удалении
-- исходного вопроса обнуляет сервис.
ALTER TABLE questions DROP CONSTRAINT IF EXISTS questions_source_owner_fk;
ALTER TABLE questions ADD CONSTRAINT questions_source_owner_fk
    FOREIGN KEY (source_question_id, owner_key) REFERENCES questions (id, owner_key);

ALTER TABLE questions DROP CONSTRAINT IF EXISTS questions_source_ck;
ALTER TABLE questions ADD CONSTRAINT questions_source_ck CHECK (source_question_id <> id);

CREATE INDEX IF NOT EXISTS questions_source_idx ON questions (source_question_id)
    WHERE source_question_id IS NOT NULL;
