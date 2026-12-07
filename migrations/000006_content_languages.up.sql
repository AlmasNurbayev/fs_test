-- Языки содержимого (4.3.2).
--
-- Языки вопроса (FR-LANG-1, FR-LANG-2, решение 79): русский больше не обязателен, у текста
-- вопроса и варианта заполнен хотя бы один из двух языков. Полноту языка (вопрос и все его
-- варианты) проверяет сервис: правило связывает строки двух таблиц.
-- Все изменения только ослабляют прежние ограничения — на базе с данными миграция проходит.
ALTER TABLE questions ALTER COLUMN text DROP NOT NULL;
ALTER TABLE questions DROP CONSTRAINT IF EXISTS questions_text_any_ck;
ALTER TABLE questions ADD CONSTRAINT questions_text_any_ck CHECK (text IS NOT NULL OR text_kk IS NOT NULL);

ALTER TABLE answer_options ALTER COLUMN text DROP NOT NULL;
ALTER TABLE answer_options DROP CONSTRAINT IF EXISTS answer_options_text_any_ck;
ALTER TABLE answer_options ADD CONSTRAINT answer_options_text_any_ck CHECK (text IS NOT NULL OR text_kk IS NOT NULL);

-- Пояснения на двух языках независимы друг от друга и от текста вопроса.
ALTER TABLE questions DROP CONSTRAINT IF EXISTS questions_explanation_kk_ck;
ALTER TABLE questions ADD CONSTRAINT questions_explanation_kk_ck CHECK (
    explanation_kk IS NULL OR btrim(explanation_kk) <> '');

-- Поиск (FR-Q-5): без coalesce у вопроса только на казахском вся колонка стала бы NULL.
ALTER TABLE questions ALTER COLUMN search SET EXPRESSION AS (
    to_tsvector('russian', coalesce(text, '')) || to_tsvector('simple', coalesce(text_kk, '')));

-- Казахское название темы и подтемы (FR-PT-1a, решение 80): необязательно; уникальность среди
-- соседних тем по-прежнему проверяется по русскому названию.
ALTER TABLE topics ADD COLUMN IF NOT EXISTS name_kk text;
ALTER TABLE topics DROP CONSTRAINT IF EXISTS topics_name_kk_ck;
ALTER TABLE topics ADD CONSTRAINT topics_name_kk_ck CHECK (name_kk IS NULL OR btrim(name_kk) <> '');
