-- Проверка ограничений схемы на тестовых данных: каждое нарушение ловится по SQLSTATE и имени ограничения.
-- Запускается scripts/check-migrations.sh на чистой базе под суперпользователем. Временная функция pg_temp живёт до конца сеанса.
\set ON_ERROR_STOP 1

CREATE FUNCTION pg_temp.expect_error(stmt text, code text, cname text DEFAULT NULL) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    got_constraint text;
BEGIN
    EXECUTE stmt;
    RAISE EXCEPTION 'FAIL: ожидалась ошибка % для: %', code, stmt;
EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS got_constraint = CONSTRAINT_NAME;
    IF SQLERRM LIKE 'FAIL:%' THEN
        RAISE;
    ELSIF SQLSTATE = code AND (cname IS NULL OR got_constraint = cname) THEN
        RAISE NOTICE 'ok % %: %', code, coalesce(got_constraint, ''), left(stmt, 60);
    ELSE
        RAISE EXCEPTION 'FAIL: ожидалась % %, получена % % (%) для: %', code, cname, SQLSTATE, got_constraint, SQLERRM, stmt;
    END IF;
END $$;

-- ---------- данные
INSERT INTO users (login, full_name) VALUES ('admin', 'Админ'), ('ivanov', 'Иванов И.И.'), ('petrov', 'Петров П.П.');
INSERT INTO clients (code, name) VALUES ('A', 'Клиент А'), ('B', 'Клиент Б');
INSERT INTO examinees (client_id, user_id, full_name) VALUES (1, 2, 'Иванов И.И.'), (2, 3, 'Петров П.П.');
INSERT INTO projects (client_id, name) VALUES (1, 'Миграция ЗУП 2 → 3'), (2, 'ЗУП у Б');
INSERT INTO software (name, short_name) VALUES ('1С:Зарплата и управление персоналом', 'ЗУП');
INSERT INTO software_versions (software_id, major, minor) VALUES (1, 3, 1), (1, 3, 2);

-- темы: 1 — библиотека, 2 — подтема библиотеки, 3 — материал клиента А
INSERT INTO topics (name) VALUES ('Расчёт отпускных');
INSERT INTO topics (name, parent_id) VALUES ('TCP/IP', 1);
INSERT INTO topics (name, owner_client_id) VALUES ('Авторский тест А', 1);

SELECT pg_temp.expect_error($$INSERT INTO users (login, full_name) VALUES ('ADMIN', 'дубль')$$, '23505');
SELECT pg_temp.expect_error($$INSERT INTO topics (name, parent_id, owner_client_id) VALUES ('x', 1, 1)$$, '23503', 'topics_parent_owner_fk');
SELECT pg_temp.expect_error($$UPDATE topics SET owner_client_id = 2 WHERE id = 1$$, '23503', 'topics_parent_owner_fk');
SELECT pg_temp.expect_error($$INSERT INTO topics (name) VALUES ('расчёт ОТПУСКНЫХ')$$, '23505', 'topics_sibling_name_uq');

SELECT pg_temp.expect_error($$INSERT INTO imports (mode, topic_id, file_name, file_size, uploaded_by) VALUES ('add', 3, 'f.xlsx', 1, 1)$$, '23503', 'imports_topic_owner_fk');
INSERT INTO imports (mode, owner_client_id, topic_id, file_name, file_size, uploaded_by) VALUES ('add', 1, 3, 'f.xlsx', 1, 1);
-- режим «обновить существующие» (решение 113): без темы, владельца и ПО; у добавления тема обязательна
INSERT INTO imports (mode, file_name, file_size, uploaded_by) VALUES ('update', 'f.xlsx', 1, 1);
SELECT pg_temp.expect_error($$INSERT INTO imports (mode, topic_id, file_name, file_size, uploaded_by) VALUES ('update', 1, 'f.xlsx', 1, 1)$$, '23514', 'imports_mode_form_ck');
SELECT pg_temp.expect_error($$INSERT INTO imports (mode, owner_client_id, file_name, file_size, uploaded_by) VALUES ('update', 1, 'f.xlsx', 1, 1)$$, '23514', 'imports_mode_form_ck');
SELECT pg_temp.expect_error($$INSERT INTO imports (mode, file_name, file_size, uploaded_by) VALUES ('add', 'f.xlsx', 1, 1)$$, '23514', 'imports_mode_form_ck');
SELECT pg_temp.expect_error($$INSERT INTO imports (mode, topic_id, file_name, file_size, uploaded_by) VALUES ('replace', 1, 'f.xlsx', 1, 1)$$, '23514', 'imports_mode_check');

-- вопросы
INSERT INTO questions (topic_id, software_id, version_from_id, type, text)
    VALUES (1, 1, 1, 'single', 'Какой документ рассчитывает отпускные?');
INSERT INTO questions (topic_id, software_id, version_from_id, type, text)
    VALUES (2, 1, 1, 'single', 'Второй вопрос библиотеки');
INSERT INTO questions (topic_id, owner_client_id, type, text) VALUES (3, 1, 'single', 'Вопрос из материала клиента А');
-- казахский перевод (4.3.2)
UPDATE questions SET text_kk = 'Жыл сайынғы демалысты қандай құжат есептейді?' WHERE id = 1;
SELECT pg_temp.expect_error($$UPDATE questions SET text_kk = '   ' WHERE id = 2$$, '23514', 'questions_text_kk_ck');
-- казахское название темы (решение 80)
UPDATE topics SET name_kk = 'Демалыс есебі' WHERE id = 1;
SELECT pg_temp.expect_error($$UPDATE topics SET name_kk = ' ' WHERE id = 1$$, '23514', 'topics_name_kk_ck');
-- языки равноправны (решение 79, миграция 000003): казахское пояснение не зависит от перевода,
-- вопрос без русского текста разрешён и находится поиском, без обоих текстов — нет
UPDATE questions SET explanation_kk = 'түсініктеме' WHERE id = 2;
SELECT pg_temp.expect_error($$UPDATE questions SET explanation_kk = ' ' WHERE id = 2$$, '23514', 'questions_explanation_kk_ck');
SELECT pg_temp.expect_error($$UPDATE questions SET text = NULL WHERE id = 2$$, '23514', 'questions_text_any_ck');
UPDATE questions SET explanation_kk = NULL WHERE id = 2;  -- иначе откат 000003 не пройдёт
BEGIN;
UPDATE questions SET text = NULL WHERE id = 1;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM questions WHERE id = 1 AND search @@ to_tsquery('simple', 'демалысты')) THEN
        RAISE EXCEPTION 'FAIL: вопрос только на казахском не находится поиском';
    END IF;
END $$;
ROLLBACK;
UPDATE questions SET explanation_kk = 'түсініктеме' WHERE id = 1;
SELECT pg_temp.expect_error($$INSERT INTO questions (topic_id, type, text) VALUES (3, 'single', 'владелец не совпал')$$, '23503', 'questions_topic_owner_fk');
SELECT pg_temp.expect_error($$INSERT INTO questions (topic_id, version_from_id, type, text) VALUES (1, 1, 'single', 'x')$$, '23514', 'questions_software_versions_ck');
SELECT pg_temp.expect_error($$UPDATE questions SET topic_id = 3 WHERE id = 1$$, '23503', 'questions_topic_owner_fk');

INSERT INTO answer_options (question_id, position, text, is_correct) VALUES
    (1, 1, 'Отпуск', true), (1, 2, 'Начисление зарплаты', false),
    (2, 1, 'Да', true), (2, 2, 'Нет', false),
    (3, 1, 'А', true), (3, 2, 'Б', false);

INSERT INTO images (owner_client_id, mime, size_bytes, width, height, sha256)
    VALUES (NULL, 'image/png', 10, 1, 1, sha256('a')), (1, 'image/png', 10, 1, 1, sha256('a'));
UPDATE answer_options SET text_kk = 'Демалыс' WHERE question_id = 1 AND position = 1;
SELECT pg_temp.expect_error($$UPDATE answer_options SET text_kk = '' WHERE question_id = 1 AND position = 2$$, '23514', 'answer_options_text_kk_ck');
SELECT pg_temp.expect_error($$UPDATE answer_options SET text = NULL WHERE question_id = 1 AND position = 2$$, '23514', 'answer_options_text_any_ck');

SELECT pg_temp.expect_error($$INSERT INTO images (mime, size_bytes, width, height, sha256) VALUES ('image/png', 10, 1, 1, sha256('a'))$$, '23505', 'images_owner_sha256_uq');
SELECT pg_temp.expect_error($$INSERT INTO question_images (question_id, image_id, owner_key, position) VALUES (1, 2, 0, 1)$$, '23503', 'question_images_image_owner_fk');
SELECT pg_temp.expect_error($$INSERT INTO question_images (question_id, image_id, owner_key, position) VALUES (1, 2, 1, 1)$$, '23503', 'question_images_question_owner_fk');
INSERT INTO question_images (question_id, image_id, owner_key, position) VALUES (1, 1, 0, 1);

-- тесты
SELECT pg_temp.expect_error($$INSERT INTO tests (project_id, client_id, name, pass_score) VALUES (2, 1, 'чужой клиент', 70)$$, '23503', 'tests_project_client_fk');
INSERT INTO tests (project_id, client_id, name, pass_score) VALUES (2, 2, 'Тест Б', 70) RETURNING id AS tb \gset
SELECT pg_temp.expect_error(format($f$INSERT INTO test_rules (test_id, client_id, topic_id, owner_key, question_count) VALUES (%s, 2, 3, 1, 1)$f$, :tb), '23514', 'test_rules_owner_allowed_ck');
SELECT pg_temp.expect_error(format($f$INSERT INTO test_rules (test_id, client_id, topic_id, owner_key, question_count) VALUES (%s, 2, 3, 0, 1)$f$, :tb), '23503', 'test_rules_topic_owner_fk');
SELECT pg_temp.expect_error(format($f$INSERT INTO test_rules (test_id, client_id, topic_id, owner_key, question_count) VALUES (%s, 1, 3, 1, 1)$f$, :tb), '23503', 'test_rules_test_client_fk');
INSERT INTO test_rules (test_id, client_id, topic_id, owner_key, question_count) VALUES (:tb, 2, 1, 0, 2);

INSERT INTO tests (project_id, client_id, name, pass_score, status) VALUES (1, 1, 'Тест А', 70, 'published') RETURNING id AS ta \gset
INSERT INTO test_rules (test_id, client_id, topic_id, owner_key, question_count) VALUES (:ta, 1, 1, 0, 1), (:ta, 1, 3, 1, 1);

-- название на любом из языков и хотя бы один язык прохождения (миграция 000003, FR-T-1, FR-T-16)
SELECT pg_temp.expect_error($$INSERT INTO tests (project_id, client_id, pass_score) VALUES (1, 1, 70)$$, '23514', 'tests_name_any_ck');
SELECT pg_temp.expect_error($$INSERT INTO tests (project_id, client_id, name, pass_score, lang_ru) VALUES (1, 1, 'без языков', 70, false)$$, '23514', 'tests_lang_any_ck');
INSERT INTO tests (project_id, client_id, name_kk, pass_score, lang_ru, lang_kk) VALUES (1, 1, 'Тек қазақша', 70, false, true);
DELETE FROM tests WHERE name IS NULL;   -- иначе не откатить
DO $$
BEGIN
    IF (SELECT value::text FROM settings WHERE key = 'test_pool_reserve_ratio') <> '1.5' THEN
        RAISE EXCEPTION 'коэффициент запаса вопросов по умолчанию';
    END IF;
END $$;

-- набор конкретных вопросов (миграция 000003, FR-T-9): число только у набора, чужой материал
-- не добавить, вопрос из набора не удалить
SELECT pg_temp.expect_error($$INSERT INTO tests (project_id, client_id, name, pass_score, question_source) VALUES (1, 1, 'набор без числа', 70, 'list')$$, '23514', 'tests_question_source_ck');
SELECT pg_temp.expect_error($$INSERT INTO tests (project_id, client_id, name, pass_score, list_count) VALUES (1, 1, 'число без набора', 70, 1)$$, '23514', 'tests_question_source_ck');
SELECT pg_temp.expect_error(format($f$INSERT INTO test_questions (test_id, client_id, question_id, owner_key, position) VALUES (%s, 2, 3, 1, 1)$f$, :tb), '23514', 'test_questions_owner_allowed_ck');
SELECT pg_temp.expect_error(format($f$INSERT INTO test_questions (test_id, client_id, question_id, owner_key, position) VALUES (%s, 2, 3, 0, 1)$f$, :tb), '23503', 'test_questions_question_owner_fk');
INSERT INTO tests (project_id, client_id, name, pass_score, question_source, list_count) VALUES (1, 1, 'Набор', 70, 'list', 1) RETURNING id AS tl \gset
INSERT INTO test_questions (test_id, client_id, question_id, owner_key, position) VALUES (:tl, 1, 3, 1, 1);
BEGIN;
INSERT INTO questions (topic_id, type, text) VALUES (1, 'single', 'в наборе') RETURNING id AS ql \gset
INSERT INTO test_questions (test_id, client_id, question_id, owner_key, position) VALUES (:tl, 1, :ql, 0, 2);
SELECT pg_temp.expect_error(format($f$DELETE FROM questions WHERE id = %s$f$, :ql), '23503', 'test_questions_question_owner_fk');
ROLLBACK;
DELETE FROM tests WHERE id = :tl;   -- набор удаляется вместе с тестированием

-- назначения: сотрудник и тест одного клиента
SELECT pg_temp.expect_error(format($f$INSERT INTO assignments (test_id, examinee_id, client_id, ends_at, time_zone, access_method, max_attempts) VALUES (%s, 2, 1, now() + interval '7 days', 'Europe/Moscow', 'password', 1)$f$, :ta), '23503', 'assignments_examinee_client_fk');
SELECT pg_temp.expect_error(format($f$INSERT INTO assignments (test_id, examinee_id, client_id, ends_at, time_zone, access_method, max_attempts) VALUES (%s, 2, 2, now() + interval '7 days', 'Europe/Moscow', 'password', 1)$f$, :ta), '23503', 'assignments_test_client_fk');
INSERT INTO assignments (test_id, examinee_id, client_id, ends_at, time_zone, access_method, max_attempts, training_group)
    VALUES (:ta, 1, 1, now() + interval '7 days', 'Europe/Moscow', 'link', 1, 'Группа 2: расчётчики')
    RETURNING id AS a1 \gset

-- у отозванной ссылки токена не остаётся (миграция 000003, решение 94)
SELECT pg_temp.expect_error(format($f$INSERT INTO access_links (assignment_id, token_hash, token, revoked_at) VALUES (%s, sha256('revoked'), 'revoked', now())$f$, :a1), '23514', 'access_links_revoked_token_ck');

-- ссылка и попытка
INSERT INTO access_links (assignment_id, token_hash) VALUES (:a1, sha256('token')) RETURNING id AS l1 \gset
INSERT INTO attempts (assignment_id, number, access_link_id, deadline_at, lang)
    VALUES (:a1, 1, :l1, now() + interval '1 hour', 'kk') RETURNING id AS t1 \gset
SELECT pg_temp.expect_error(format($f$INSERT INTO attempts (assignment_id, number, deadline_at, lang) VALUES (%s, 2, now() + interval '1 hour', 'ru')$f$, :a1), '23505', 'attempts_one_active_uq');
SELECT pg_temp.expect_error(format($f$UPDATE attempts SET annulled_at = now(), annulled_by = 1, annul_reason = 'x' WHERE id = %s$f$, :t1), '23514', 'attempts_annul_ck');

INSERT INTO attempt_questions (attempt_id, position, question_id, option_order, option_keys)
    VALUES (:t1, 1, 1, ARRAY[2, 1]::bigint[], ARRAY['k7', 'q2']),
           (:t1, 2, 3, ARRAY[5, 6]::bigint[], ARRAY['x1', 'y9']);
SELECT pg_temp.expect_error(format($f$INSERT INTO attempt_questions (attempt_id, position, question_id, option_order, option_keys) VALUES (%s, 3, 1, ARRAY[1,2]::bigint[], ARRAY['a','b'])$f$, :t1), '23505', 'attempt_questions_no_repeat_uq');
SELECT pg_temp.expect_error(format($f$UPDATE attempt_questions SET status = 'answered', issued_at = now(), answered_at = now(), selected_option_ids = ARRAY[99]::bigint[] WHERE attempt_id = %s AND position = 1$f$, :t1), '23514', 'attempt_questions_selected_ck');
SELECT pg_temp.expect_error(format($f$UPDATE attempt_questions SET status = 'answered', issued_at = now(), selected_option_ids = ARRAY[1]::bigint[] WHERE attempt_id = %s AND position = 1$f$, :t1), '23514', 'attempt_questions_answered_ck');
UPDATE attempt_questions SET status = 'answered', issued_at = now(), answered_at = now(),
       selected_option_ids = ARRAY[1]::bigint[], last_seq = 1 WHERE attempt_id = :t1 AND position = 1;

-- журнал событий
INSERT INTO attempt_events (attempt_id, type, seq) VALUES (:t1, 'answer', 1);
SELECT tableoid::regclass AS event_partition FROM attempt_events;

-- завершение
SELECT pg_temp.expect_error(format($f$UPDATE attempts SET status = 'finished' WHERE id = %s$f$, :t1), '23514', 'attempts_status_ck');
UPDATE attempts SET status = 'finished', finished_at = now(), finish_reason = 'user',
       score = 1, max_score = 2, percent = 50, passed = false WHERE id = :t1;
SELECT pg_temp.expect_error(format($f$UPDATE attempts SET annulled_at = now(), annulled_by = 1 WHERE id = %s$f$, :t1), '23514', 'attempts_annul_ck');
UPDATE attempts SET annulled_at = now(), annulled_by = 1, annul_reason = 'ответы за 2 секунды' WHERE id = :t1;

-- версии ПО: релиз — третье число (миграция 000003, решение 71)
SELECT pg_temp.expect_error($$INSERT INTO software_versions (software_id, major, minor) VALUES (1, 3, 1)$$, '23505', 'software_versions_number_uq');
SELECT pg_temp.expect_error($$INSERT INTO software_versions (software_id, major, minor, release) VALUES (1, 3, 1, 10000)$$, '23514', 'software_versions_release_ck');
INSERT INTO software_versions (software_id, major, minor, release) VALUES (1, 3, 1, 25), (1, 3, 1, 9), (1, 3, 10, 0);
DO $$
BEGIN
    -- порядок: 3.1.0 < 3.1.9 < 3.1.25 < 3.2.0 < 3.10.0 (числа, а не строки)
    IF (SELECT string_agg(format('%s.%s.%s', major, minor, release), ' ' ORDER BY sort_key)
        FROM software_versions WHERE software_id = 1) <> '3.1.0 3.1.9 3.1.25 3.2.0 3.10.0' THEN
        RAISE EXCEPTION 'FAIL: порядок версий по sort_key';
    END IF;
END $$;

-- копия «на основе» ссылается на другой вопрос того же владельца (миграция 000003, решение 74)
SELECT pg_temp.expect_error($$UPDATE questions SET source_question_id = 1 WHERE id = 3$$, '23503', 'questions_source_owner_fk');
SELECT pg_temp.expect_error($$UPDATE questions SET source_question_id = 2 WHERE id = 2$$, '23514', 'questions_source_ck');
UPDATE questions SET source_question_id = 1 WHERE id = 2;

-- сотрудники: табельный номер уникален внутри клиента (миграция 000002, решение 70)
UPDATE examinees SET personnel_no = '007' WHERE id = 1;
INSERT INTO users (login, full_name) VALUES ('ivanov2', 'Иванов И.И.'), ('ivanov3', 'Иванов И.И.');
SELECT pg_temp.expect_error($$INSERT INTO examinees (client_id, user_id, full_name, personnel_no) SELECT 1, id, 'Иванов И.И.', '007' FROM users WHERE login = 'ivanov2'$$, '23505', 'examinees_client_personnel_no_uq');
-- тот же номер у другого клиента и тёзка без номера — допустимы
INSERT INTO examinees (client_id, user_id, full_name, personnel_no) SELECT 2, id, 'Иванов И.И.', '007' FROM users WHERE login = 'ivanov2';
INSERT INTO examinees (client_id, user_id, full_name) SELECT 1, id, 'Иванов И.И.' FROM users WHERE login = 'ivanov3';

-- сессии
INSERT INTO auth_sessions (user_id, token_hash, expires_at) VALUES (1, sha256('s1'), now() + interval '7 days');
SELECT pg_temp.expect_error($$UPDATE auth_sessions SET revoked_at = now() WHERE token_hash = sha256('s1')$$, '23514', 'auth_sessions_revoke_ck');
SELECT pg_temp.expect_error($$UPDATE auth_sessions SET revoked_at = now(), revoke_reason = 'whatever' WHERE token_hash = sha256('s1')$$, '23514', 'auth_sessions_revoke_ck');
UPDATE auth_sessions SET revoked_at = now(), revoked_by = 1, revoke_reason = 'admin' WHERE token_hash = sha256('s1');
SELECT pg_temp.expect_error(format($f$INSERT INTO attempts (assignment_id, number, deadline_at, lang) VALUES (%s, 2, now() + interval '1 hour', 'en')$f$, :a1), '23514', 'attempts_lang_ck');
INSERT INTO attempts (assignment_id, number, deadline_at, lang) VALUES (:a1, 2, now() + interval '1 hour', 'ru');

-- поиск
SELECT count(*) = 1 AS fts_works FROM questions WHERE search @@ plainto_tsquery('russian', 'отпускные документ');
SELECT count(*) = 1 AS fts_kk_works FROM questions WHERE search @@ plainto_tsquery('simple', 'демалысты');

-- лимиты картинок по умолчанию (FR-IMG-3, миграция 000003)
DO $$
BEGIN
    IF (SELECT count(*) FROM settings
        WHERE (key, value) IN (('image_max_bytes', '2097152'), ('image_max_side', '2000'))) <> 2 THEN
        RAISE EXCEPTION 'FAIL: неверные лимиты картинок в settings';
    END IF;
END $$;

-- Использованность вопроса определяется по попыткам (решение 101): отметки в questions нет,
-- а индекс (question_id, attempt_id) на месте.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'questions' AND column_name = 'first_used_at') THEN
        RAISE EXCEPTION 'FAIL: questions.first_used_at должна быть удалена';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'attempt_questions_question_attempt_idx')
       OR EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'attempt_questions_question_idx') THEN
        RAISE EXCEPTION 'FAIL: индекс attempt_questions (question_id, attempt_id)';
    END IF;
END $$;

\echo ALL_CHECKS_PASSED
