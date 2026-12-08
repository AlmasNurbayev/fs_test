-- Тестирование из набора конкретных вопросов вместо правил по темам (FR-T-9, решение 91).

-- Откуда берутся вопросы: по темам (test_rules) или из набора (test_questions); list_count —
-- сколько случайных вопросов набора выдаётся, задано только для набора.
ALTER TABLE tests ADD COLUMN IF NOT EXISTS question_source text NOT NULL DEFAULT 'rules';
ALTER TABLE tests ADD COLUMN IF NOT EXISTS list_count integer;
ALTER TABLE tests DROP CONSTRAINT IF EXISTS tests_question_source_ck;
ALTER TABLE tests ADD CONSTRAINT tests_question_source_ck CHECK (
    (question_source = 'rules' AND list_count IS NULL) OR
    (question_source = 'list' AND list_count IS NOT NULL AND list_count > 0));

-- Набор вопросов тестирования. owner_key — владелец вопроса: библиотека или клиент
-- тестирования (FR-OWN-2). Вопрос из набора не удаляется (без ON DELETE).
CREATE TABLE IF NOT EXISTS test_questions (
    test_id      bigint NOT NULL,
    client_id    bigint NOT NULL,
    question_id  bigint NOT NULL,
    owner_key    bigint NOT NULL,
    position     integer NOT NULL CHECK (position >= 1),
    PRIMARY KEY (test_id, question_id),
    CONSTRAINT test_questions_test_client_fk FOREIGN KEY (test_id, client_id)
        REFERENCES tests (id, client_id) ON DELETE CASCADE,
    CONSTRAINT test_questions_question_owner_fk FOREIGN KEY (question_id, owner_key)
        REFERENCES questions (id, owner_key),
    CONSTRAINT test_questions_owner_allowed_ck CHECK (owner_key IN (0, client_id))
);
CREATE INDEX IF NOT EXISTS test_questions_question_idx ON test_questions (question_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON test_questions TO ts_app;
