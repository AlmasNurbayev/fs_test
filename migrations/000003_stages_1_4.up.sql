-- Схема этапов 1.3–4: изменения после 000002, собранные в одну миграцию (решение 107).
-- До 09.12.2026 это были миграции 000003–000011; на стендах они не раскатывались, поэтому
-- их объединили. Разделы ниже идут в прежнем порядке и названы по прежним миграциям.
-- Каждый раздел идемпотентен (NFR-M-2b), миграция накатывается на базу с данными 000002.

-- ===== 000003_software_versions_release

-- Релиз — третье число версии ПО: «ЗУП 3.1.25» = мажор 3, минор 1, релиз 25 (FR-PT-7, решение 71).
-- Уже заведённые версии получают релиз 0: «3.1» становится «3.1.0», порядок версий не меняется.
-- Миграция только добавляет данные и ослабляет уникальность, поэтому на стендах с данными безопасна.

ALTER TABLE software_versions ADD COLUMN IF NOT EXISTS release smallint NOT NULL DEFAULT 0;
ALTER TABLE software_versions DROP CONSTRAINT IF EXISTS software_versions_release_ck;
ALTER TABLE software_versions ADD CONSTRAINT software_versions_release_ck CHECK (release >= 0 AND release < 10000);

-- Уникальна тройка номеров в пределах ПО (было — пара мажор, минор).
ALTER TABLE software_versions DROP CONSTRAINT IF EXISTS software_versions_software_id_major_minor_key;
ALTER TABLE software_versions DROP CONSTRAINT IF EXISTS software_versions_number_uq;
ALTER TABLE software_versions ADD CONSTRAINT software_versions_number_uq UNIQUE (software_id, major, minor, release);

-- Сравнимый номер версии: major·10⁸ + minor·10⁴ + release. Три числа не помещаются в integer,
-- поэтому вычисляемый столбец пересоздаётся как bigint (на него не ссылаются ни ключи, ни индексы).
ALTER TABLE software_versions DROP COLUMN IF EXISTS sort_key;
ALTER TABLE software_versions ADD COLUMN sort_key bigint
    GENERATED ALWAYS AS (major::bigint * 100000000 + minor::bigint * 10000 + release) STORED;

-- ===== 000004_questions_source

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

-- ===== 000005_image_limits

-- Лимиты картинок по умолчанию (FR-IMG-3, решение 76): файл не больше 2 МБ, каждая сторона —
-- не больше 2000 пикселей. Размер файла меняется, только если стоит прежнее значение по
-- умолчанию: заданное администратором не затирается. Уже загруженные картинки не трогаются —
-- лимиты проверяются при загрузке.
INSERT INTO settings (key, value) VALUES ('image_max_side', '2000') ON CONFLICT (key) DO NOTHING;

UPDATE settings SET value = '2097152', updated_at = now()
WHERE key = 'image_max_bytes' AND value = '5242880' AND updated_by IS NULL;

-- ===== 000006_content_languages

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

-- ===== 000007_tests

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

-- ===== 000008_project_code_optional

-- Код проекта больше не используется (FR-PT-1, решение 88): в API и интерфейсе его нет.
-- Колонка и индекс projects_client_code_uq остаются: прежние коды не теряются, а новые
-- проекты получают NULL (уникальный индекс значения NULL не сравнивает).
-- Изменение только ослабляет ограничение — на базе с данными миграция проходит.
ALTER TABLE projects ALTER COLUMN code DROP NOT NULL;

-- ===== 000009_test_question_list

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

-- ===== 000010_access_link_token

-- Одноразовую ссылку можно посмотреть повторно (FR-AS-4, решение 94): кроме хеша, по
-- которому проверяется вход, хранится сам токен.
ALTER TABLE access_links ADD COLUMN IF NOT EXISTS token text;

-- У отозванной ссылки токена нет. Новый столбец у прежних строк пуст, поэтому ограничение
-- проходит и на базе с данными.
ALTER TABLE access_links DROP CONSTRAINT IF EXISTS access_links_revoked_token_ck;
ALTER TABLE access_links ADD CONSTRAINT access_links_revoked_token_ck CHECK (revoked_at IS NULL OR token IS NULL);

-- ===== 000011_questions_used_by_attempts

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
