-- Этап 3 «Тестирования и назначения» (решения 83, 84).

-- Название тестирования — на русском, казахском или обоих (FR-T-1, FR-LANG-1).
ALTER TABLE tests ALTER COLUMN name DROP NOT NULL;
ALTER TABLE tests DROP CONSTRAINT IF EXISTS tests_name_any_ck;
ALTER TABLE tests ADD CONSTRAINT tests_name_any_ck CHECK (name IS NOT NULL OR name_kk IS NOT NULL);

-- Языки прохождения, отмеченные автором: хотя бы один (FR-T-16).
ALTER TABLE tests ADD COLUMN IF NOT EXISTS lang_ru boolean NOT NULL DEFAULT true;
ALTER TABLE tests ADD COLUMN IF NOT EXISTS lang_kk boolean NOT NULL DEFAULT false;
ALTER TABLE tests DROP CONSTRAINT IF EXISTS tests_lang_any_ck;
ALTER TABLE tests ADD CONSTRAINT tests_lang_any_ck CHECK (lang_ru OR lang_kk);

-- Язык выбирается один раз перед стартом и действует всю попытку (FR-LANG-6, FR-LANG-7).
-- Значение по умолчанию нужно только для уже существующих строк.
ALTER TABLE attempts ADD COLUMN IF NOT EXISTS lang text NOT NULL DEFAULT 'ru';
ALTER TABLE attempts ALTER COLUMN lang DROP DEFAULT;
ALTER TABLE attempts DROP CONSTRAINT IF EXISTS attempts_lang_ck;
ALTER TABLE attempts ADD CONSTRAINT attempts_lang_ck CHECK (lang IN ('ru', 'kk'));

-- Язык ответа на каждом вопросе стал лишним: он равен языку попытки.
ALTER TABLE attempt_questions DROP CONSTRAINT IF EXISTS attempt_questions_answered_ck;
ALTER TABLE attempt_questions ADD CONSTRAINT attempt_questions_answered_ck CHECK (
    status <> 'answered' OR (selected_option_ids IS NOT NULL AND answered_at IS NOT NULL));
ALTER TABLE attempt_questions DROP COLUMN IF EXISTS answer_lang;

-- Предупреждение о повторах: подходящих вопросов меньше, чем берётся, × коэффициент (FR-T-4).
INSERT INTO settings (key, value) VALUES ('test_pool_reserve_ratio', '1.5') ON CONFLICT (key) DO NOTHING;
