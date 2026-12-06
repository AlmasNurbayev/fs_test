-- Начальная схема системы тестирования.
-- Требования: docs/REQUIREMENTS.md (v0.15). Описание схемы и решений: docs/DB_SCHEMA.md.
--
-- Соглашения:
--   * ключи — bigint identity; временные метки — timestamptz (UTC); updated_at выставляет приложение;
--   * перечисления — text + CHECK (проще менять миграциями, чем enum-типы);
--   * «архивация» = is_active = false, физически сущности со связями не удаляются;
--   * триггеров и хранимых функций нет: база охраняет данные только декларативно (внешние ключи,
--     в том числе составные, CHECK, уникальные индексы) и правами ролей; остальная логика — в Go;
--   * важные ограничения названы явно: по имени ограничения сервис переводит ошибку БД в ошибку API.
--   * миграция идемпотентна (NFR-M-2b): CREATE ... IF NOT EXISTS, вставка данных — ON CONFLICT DO NOTHING;
--     повторный запуск на уже созданной схеме ничего не меняет и не падает.
--
-- Владелец материала: owner_client_id NULL — библиотека организатора, иначе материал клиента.
-- Для составных внешних ключей используется owner_key = coalesce(owner_client_id, 0):
-- внешний ключ с NULL в одной из колонок PostgreSQL не проверяет.

-- =====================================================================
-- Пользователи, роли
-- =====================================================================

CREATE TABLE IF NOT EXISTS users (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    login               text NOT NULL CHECK (login <> '' AND login = btrim(login)),
    email               text,
    password_hash       text,                 -- пусто, если вход только по ссылке (FR-AS-4)
    full_name           text NOT NULL,
    -- язык интерфейса тестируемого и вопросов по умолчанию (FR-LANG-6, FR-LANG-8)
    preferred_lang      text NOT NULL DEFAULT 'ru' CHECK (preferred_lang IN ('ru', 'kk')),
    is_active           boolean NOT NULL DEFAULT true,
    -- пароль задал не сам пользователь (первый администратор из окружения, создание или
    -- сброс администратором): до смены пароля доступны только профиль, смена пароля и выход (FR-AU-8)
    must_change_password boolean NOT NULL DEFAULT false,
    last_login_at       timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS users_login_uq ON users (lower(login));  -- логин уникален во всей системе (FR-CL-7)

-- Неудачные входы по паре «логин + IP» (FR-AU-4). Учётная запись целиком не блокируется.
-- login — введённый логин в нижнем регистре, в том числе несуществующий. Успешный вход удаляет строку,
-- старые строки удаляет фоновая задача.
CREATE TABLE IF NOT EXISTS login_failures (
    login           text NOT NULL,
    ip              inet NOT NULL,
    failures        integer NOT NULL CHECK (failures > 0),
    last_failed_at  timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz,
    PRIMARY KEY (login, ip)
);
CREATE INDEX IF NOT EXISTS login_failures_last_idx ON login_failures (last_failed_at);

CREATE TABLE IF NOT EXISTS user_roles (
    user_id  bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    role     text NOT NULL CHECK (role IN ('admin', 'author', 'manager', 'client_rep', 'examinee')),
    PRIMARY KEY (user_id, role)
);

-- =====================================================================
-- Клиенты, сотрудники, проекты
-- =====================================================================

CREATE TABLE IF NOT EXISTS clients (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code          text NOT NULL CHECK (code <> ''),
    name          text NOT NULL CHECK (name <> ''),
    inn           text,
    contact_name  text,
    email         text,
    phone         text,
    note          text,
    is_active     boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS clients_code_uq ON clients (lower(code));

-- Менеджер: свои клиенты (FR-ROLE-2); представитель клиента: ровно один (проверка в сервисе).
CREATE TABLE IF NOT EXISTS user_clients (
    user_id    bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    client_id  bigint NOT NULL REFERENCES clients,
    PRIMARY KEY (user_id, client_id)
);
CREATE INDEX IF NOT EXISTS user_clients_client_idx ON user_clients (client_id);

-- Сотрудник принадлежит одному клиенту; у каждого своя учётная запись (FR-CL-4).
CREATE TABLE IF NOT EXISTS examinees (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id     bigint NOT NULL REFERENCES clients,
    user_id       bigint NOT NULL UNIQUE REFERENCES users,
    full_name     text NOT NULL CHECK (full_name <> ''),
    email         text,
    position      text,       -- текущие значения = последняя запись examinee_job_history
    department    text,
    personnel_no  text,
    is_active     boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT examinees_id_client_uq UNIQUE (id, client_id)
);
CREATE INDEX IF NOT EXISTS examinees_client_idx ON examinees (client_id);

-- История должностей и подразделений, только добавление (FR-CL-8).
CREATE TABLE IF NOT EXISTS examinee_job_history (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    examinee_id  bigint NOT NULL REFERENCES examinees,
    position     text,
    department   text,
    valid_from   date NOT NULL,
    created_by   bigint REFERENCES users,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS examinee_job_history_examinee_idx ON examinee_job_history (examinee_id, valid_from DESC, id DESC);

-- Проект клиента — контейнер тестов и назначений; своих вопросов нет (FR-PT-1).
CREATE TABLE IF NOT EXISTS projects (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id    bigint NOT NULL REFERENCES clients,
    code         text NOT NULL CHECK (code <> ''),
    name         text NOT NULL CHECK (name <> ''),
    description  text,
    is_active    boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_id_client_uq UNIQUE (id, client_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS projects_client_code_uq ON projects (client_id, lower(code));

-- =====================================================================
-- Справочник ПО и версий (FR-PT-7)
-- =====================================================================

CREATE TABLE IF NOT EXISTS software (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL CHECK (name <> ''),
    short_name  text NOT NULL CHECK (short_name <> ''),   -- «ЗУП»; используется в интерфейсе
    is_active   boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS software_name_uq ON software (lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS software_short_name_uq ON software (lower(short_name));

CREATE TABLE IF NOT EXISTS software_versions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    software_id  bigint NOT NULL REFERENCES software,
    major        smallint NOT NULL CHECK (major >= 0),
    minor        smallint NOT NULL CHECK (minor >= 0 AND minor < 10000),
    sort_key     integer GENERATED ALWAYS AS (major * 10000 + minor) STORED,  -- порядок версий
    is_active    boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (software_id, major, minor),
    CONSTRAINT software_versions_id_software_uq UNIQUE (id, software_id)  -- «версия того же ПО»
);

-- =====================================================================
-- Банк вопросов: темы, вопросы, варианты, картинки
-- =====================================================================

-- id темы и есть её код (FR-PT-1a).
CREATE TABLE IF NOT EXISTS topics (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id        bigint,
    owner_client_id  bigint REFERENCES clients,
    owner_key        bigint GENERATED ALWAYS AS (coalesce(owner_client_id, 0)) STORED,
    name             text NOT NULL CHECK (btrim(name) <> ''),
    description      text,
    is_active        boolean NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT topics_id_owner_uq UNIQUE (id, owner_key),
    -- подтема того же владельца, что родитель (FR-PT-1a)
    CONSTRAINT topics_parent_owner_fk FOREIGN KEY (parent_id, owner_key) REFERENCES topics (id, owner_key)
);
-- Имена соседних тем уникальны — нужно для поиска темы по пути при импорте (разд. 5).
CREATE UNIQUE INDEX IF NOT EXISTS topics_sibling_name_uq ON topics (owner_key, parent_id, lower(name)) NULLS NOT DISTINCT;
CREATE INDEX IF NOT EXISTS topics_parent_idx ON topics (parent_id);

-- Журнал импортов (FR-IMP-7). Создаётся до вопросов: вопрос помнит, каким импортом создан.
CREATE TABLE IF NOT EXISTS imports (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    status           text NOT NULL DEFAULT 'preview'
                     CHECK (status IN ('preview', 'committed', 'cancelled', 'failed')),
    mode             text NOT NULL CHECK (mode IN ('add', 'add_update')),
    owner_client_id  bigint REFERENCES clients,     -- авторские права (FR-IMP-1); NULL — библиотека
    owner_key        bigint GENERATED ALWAYS AS (coalesce(owner_client_id, 0)) STORED,
    topic_id         bigint NOT NULL,               -- одна тема на весь файл (FR-IMP-1), того же владельца
    software_id      bigint REFERENCES software,
    version_from_id  bigint,
    version_to_id    bigint,
    file_name        text NOT NULL,
    file_path        text,                          -- на локальном диске; NULL после чистки по сроку
    file_size        bigint NOT NULL CHECK (file_size > 0),
    file_sha256      bytea CHECK (octet_length(file_sha256) = 32),
    created_cnt      integer NOT NULL DEFAULT 0,
    updated_cnt      integer NOT NULL DEFAULT 0,
    skipped_cnt      integer NOT NULL DEFAULT 0,
    error_cnt        integer NOT NULL DEFAULT 0,
    report           jsonb,                         -- ошибки и предупреждения предпросмотра
    uploaded_by      bigint NOT NULL REFERENCES users,
    created_at       timestamptz NOT NULL DEFAULT now(),
    committed_at     timestamptz,
    CONSTRAINT imports_topic_owner_fk FOREIGN KEY (topic_id, owner_key) REFERENCES topics (id, owner_key),
    FOREIGN KEY (version_from_id, software_id) REFERENCES software_versions (id, software_id),
    FOREIGN KEY (version_to_id, software_id) REFERENCES software_versions (id, software_id),
    CHECK (software_id IS NOT NULL OR (version_from_id IS NULL AND version_to_id IS NULL))
);
CREATE INDEX IF NOT EXISTS imports_created_idx ON imports (created_at DESC);

CREATE TABLE IF NOT EXISTS questions (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    topic_id         bigint NOT NULL,
    owner_client_id  bigint REFERENCES clients,   -- владелец темы; совпадение гарантирует questions_topic_owner_fk
    owner_key        bigint GENERATED ALWAYS AS (coalesce(owner_client_id, 0)) STORED,
    software_id      bigint REFERENCES software,
    version_from_id  bigint,                       -- диапазон применимости (FR-Q-11)
    version_to_id    bigint,                       -- NULL — по последнюю версию
    type             text NOT NULL CHECK (type IN ('single', 'multi')),
    text             text NOT NULL CHECK (btrim(text) <> ''),
    -- казахский перевод (4.3.2): NULL — перевода нет. Полноту (тексты всех вариантов) проверяет сервис (FR-LANG-2).
    text_kk          text CONSTRAINT questions_text_kk_ck CHECK (text_kk IS NULL OR btrim(text_kk) <> ''),
    weight           numeric(6,2) NOT NULL DEFAULT 1 CHECK (weight > 0),
    difficulty       smallint CHECK (difficulty BETWEEN 1 AND 3),
    explanation      text,
    explanation_kk   text,
    no_shuffle       boolean NOT NULL DEFAULT false,  -- FR-Q-9
    is_active        boolean NOT NULL DEFAULT true,   -- отключение для всех (методист)
    first_used_at    timestamptz,                     -- первое попадание в попытку (FR-Q-7)
    import_id        bigint REFERENCES imports,
    -- FR-Q-5: русский текст — с русской морфологией, казахский — без (словаря для казахского в PostgreSQL нет)
    search           tsvector GENERATED ALWAYS AS (
                         to_tsvector('russian', text) || to_tsvector('simple', coalesce(text_kk, ''))) STORED,
    created_by       bigint REFERENCES users,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT questions_id_owner_uq UNIQUE (id, owner_key),
    -- вопрос того же владельца, что и тема (FR-OWN-1)
    CONSTRAINT questions_topic_owner_fk FOREIGN KEY (topic_id, owner_key) REFERENCES topics (id, owner_key),
    -- обе версии — версии ПО вопроса (FR-Q-11)
    CONSTRAINT questions_version_from_fk FOREIGN KEY (version_from_id, software_id)
        REFERENCES software_versions (id, software_id),
    CONSTRAINT questions_version_to_fk FOREIGN KEY (version_to_id, software_id)
        REFERENCES software_versions (id, software_id),
    CONSTRAINT questions_software_versions_ck CHECK (
        (software_id IS NULL AND version_from_id IS NULL AND version_to_id IS NULL)
        OR (software_id IS NOT NULL AND version_from_id IS NOT NULL)
    ),
    -- казахское пояснение — только у переведённого вопроса
    CONSTRAINT questions_explanation_kk_ck CHECK (
        explanation_kk IS NULL OR (text_kk IS NOT NULL AND btrim(explanation_kk) <> ''))
);
CREATE INDEX IF NOT EXISTS questions_topic_idx ON questions (topic_id) WHERE is_active;
CREATE INDEX IF NOT EXISTS questions_owner_idx ON questions (owner_client_id);
CREATE INDEX IF NOT EXISTS questions_software_idx ON questions (software_id);
CREATE INDEX IF NOT EXISTS questions_search_idx ON questions USING gin (search);
CREATE INDEX IF NOT EXISTS questions_dup_idx ON questions (topic_id, md5(lower(text)));  -- поиск дублей (FR-Q-8)

CREATE TABLE IF NOT EXISTS answer_options (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    question_id  bigint NOT NULL REFERENCES questions ON DELETE CASCADE,
    position     smallint NOT NULL CHECK (position BETWEEN 1 AND 10),
    text         text NOT NULL CHECK (btrim(text) <> ''),
    text_kk      text CONSTRAINT answer_options_text_kk_ck CHECK (text_kk IS NULL OR btrim(text_kk) <> ''),  -- FR-LANG-1
    is_correct   boolean NOT NULL DEFAULT false,
    UNIQUE (question_id, position)
);
-- «2–10 вариантов, хотя бы один правильный, у одиночного ровно один» — проверка в сервисе (FR-Q-4).

-- Картинки: метаданные отдельно от байтов (разд. 7.2). Дедупликация только внутри владельца (FR-OWN-5).
CREATE TABLE IF NOT EXISTS images (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_client_id  bigint REFERENCES clients,
    owner_key        bigint GENERATED ALWAYS AS (coalesce(owner_client_id, 0)) STORED,
    mime             text NOT NULL CHECK (mime IN ('image/png', 'image/jpeg', 'image/gif', 'image/webp')),
    size_bytes       integer NOT NULL CHECK (size_bytes > 0),
    width            integer NOT NULL CHECK (width > 0),
    height           integer NOT NULL CHECK (height > 0),
    sha256           bytea NOT NULL CHECK (octet_length(sha256) = 32),
    uploaded_by      bigint REFERENCES users,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT images_owner_sha256_uq UNIQUE (owner_key, sha256),
    CONSTRAINT images_id_owner_uq UNIQUE (id, owner_key)
);

CREATE TABLE IF NOT EXISTS image_blobs (
    image_id  bigint NOT NULL REFERENCES images ON DELETE CASCADE,
    variant   text NOT NULL CHECK (variant IN ('original', 'preview')),
    data      bytea NOT NULL,
    PRIMARY KEY (image_id, variant)
);
-- PNG/JPEG/WebP уже сжаты: храним вне строки без повторного сжатия.
ALTER TABLE image_blobs ALTER COLUMN data SET STORAGE EXTERNAL;

-- Картинка и вопрос одного владельца (FR-OWN-5): оба внешних ключа идут через owner_key.
CREATE TABLE IF NOT EXISTS question_images (
    question_id  bigint NOT NULL,
    image_id     bigint NOT NULL,
    owner_key    bigint NOT NULL,
    position     smallint NOT NULL CHECK (position >= 1),
    PRIMARY KEY (question_id, position),
    CONSTRAINT question_images_question_owner_fk FOREIGN KEY (question_id, owner_key)
        REFERENCES questions (id, owner_key) ON DELETE CASCADE,
    CONSTRAINT question_images_image_owner_fk FOREIGN KEY (image_id, owner_key)
        REFERENCES images (id, owner_key)
);
CREATE INDEX IF NOT EXISTS question_images_image_idx ON question_images (image_id);

-- Вопрос отключён менеджером только для одного клиента (FR-Q-10).
CREATE TABLE IF NOT EXISTS client_question_exclusions (
    client_id    bigint NOT NULL REFERENCES clients,
    question_id  bigint NOT NULL REFERENCES questions,
    excluded_by  bigint NOT NULL REFERENCES users,
    excluded_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (client_id, question_id)
);

-- =====================================================================
-- Тесты и правила отбора
-- =====================================================================

CREATE TABLE IF NOT EXISTS tests (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id          bigint NOT NULL,
    client_id           bigint NOT NULL,           -- клиент проекта; совпадение гарантирует tests_project_client_fk
    software_version_id bigint REFERENCES software_versions,   -- FR-T-15
    name                text NOT NULL CHECK (name <> ''),
    name_kk             text CONSTRAINT tests_name_kk_ck CHECK (name_kk IS NULL OR btrim(name_kk) <> ''),  -- FR-LANG-1
    description         text,
    description_kk      text,
    time_limit_sec      integer CHECK (time_limit_sec > 0),
    pass_mode           text NOT NULL DEFAULT 'percent' CHECK (pass_mode IN ('percent', 'points')),
    pass_score          numeric(8,2) NOT NULL CHECK (pass_score >= 0),
    max_attempts        smallint NOT NULL DEFAULT 1 CHECK (max_attempts >= 1),
    shuffle_questions   boolean NOT NULL DEFAULT true,
    shuffle_options     boolean NOT NULL DEFAULT true,
    scoring_mode        text NOT NULL DEFAULT 'all_or_nothing' CHECK (scoring_mode IN ('all_or_nothing', 'partial')),
    navigation          text NOT NULL DEFAULT 'free' CHECK (navigation IN ('free', 'linear')),
    result_visibility   text NOT NULL DEFAULT 'summary'
                        CHECK (result_visibility IN ('none', 'summary', 'review', 'review_with_answers')),
    avoid_repeats       boolean NOT NULL DEFAULT false,    -- FR-T-8
    issue_certificate   boolean NOT NULL DEFAULT false,    -- FR-RE-6
    status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
    first_assigned_at   timestamptz,                       -- после него тест не меняется (FR-T-14)
    created_by          bigint REFERENCES users,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tests_id_client_uq UNIQUE (id, client_id),
    CONSTRAINT tests_project_client_fk FOREIGN KEY (project_id, client_id) REFERENCES projects (id, client_id),
    CHECK (pass_mode <> 'percent' OR pass_score <= 100)
);
CREATE INDEX IF NOT EXISTS tests_project_idx ON tests (project_id);

-- Тема правила — организатора или клиента теста (FR-OWN-2):
-- client_id сверяется с тестом, owner_key — с темой, CHECK связывает одно с другим.
CREATE TABLE IF NOT EXISTS test_rules (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    test_id            bigint NOT NULL,
    client_id          bigint NOT NULL,
    topic_id           bigint NOT NULL,
    owner_key          bigint NOT NULL,
    include_subtopics  boolean NOT NULL DEFAULT true,
    question_count     integer NOT NULL CHECK (question_count > 0),
    position           smallint NOT NULL DEFAULT 1,
    UNIQUE (test_id, topic_id),
    CONSTRAINT test_rules_test_client_fk FOREIGN KEY (test_id, client_id)
        REFERENCES tests (id, client_id) ON DELETE CASCADE,
    CONSTRAINT test_rules_topic_owner_fk FOREIGN KEY (topic_id, owner_key) REFERENCES topics (id, owner_key),
    CONSTRAINT test_rules_owner_allowed_ck CHECK (owner_key IN (0, client_id))
);

-- =====================================================================
-- Назначения и одноразовые ссылки
-- =====================================================================

-- Сотрудник и тест одного клиента (FR-AS-1): оба внешних ключа идут через client_id.
CREATE TABLE IF NOT EXISTS assignments (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    test_id              bigint NOT NULL,
    examinee_id          bigint NOT NULL,
    client_id            bigint NOT NULL,
    starts_at            timestamptz,
    ends_at              timestamptz NOT NULL,             -- срок прохождения (FR-AS-2)
    time_zone            text NOT NULL,                    -- IANA-пояс, выбранный при назначении
    access_method        text NOT NULL CHECK (access_method IN ('password', 'link')),
    max_attempts         smallint NOT NULL CHECK (max_attempts >= 1),
    extra_attempts       smallint NOT NULL DEFAULT 0 CHECK (extra_attempts >= 0),  -- FR-AS-6
    training_group       text,                             -- учебная группа (FR-AS-2)
    comment              text,
    examinee_position    text,                             -- на момент назначения (FR-AS-1)
    examinee_department  text,
    revoked_at           timestamptz,
    revoked_by           bigint REFERENCES users,
    created_by           bigint REFERENCES users,
    created_at           timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT assignments_test_client_fk FOREIGN KEY (test_id, client_id) REFERENCES tests (id, client_id),
    CONSTRAINT assignments_examinee_client_fk FOREIGN KEY (examinee_id, client_id)
        REFERENCES examinees (id, client_id),
    CHECK (starts_at IS NULL OR starts_at < ends_at),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);
CREATE INDEX IF NOT EXISTS assignments_examinee_idx ON assignments (examinee_id);
CREATE INDEX IF NOT EXISTS assignments_test_group_idx ON assignments (test_id, training_group);

-- Одна ссылка = одна попытка (FR-AS-4); использованная ссылка — та, на которую ссылается попытка.
CREATE TABLE IF NOT EXISTS access_links (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assignment_id  bigint NOT NULL REFERENCES assignments,
    token_hash     bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),  -- в базе только хеш
    created_by     bigint REFERENCES users,
    created_at     timestamptz NOT NULL DEFAULT now(),
    revoked_at     timestamptz,
    CONSTRAINT access_links_id_assignment_uq UNIQUE (id, assignment_id)
);
CREATE INDEX IF NOT EXISTS access_links_assignment_idx ON access_links (assignment_id);

-- Серверные сессии (FR-AU-2): вход по паролю и по одноразовой ссылке.
-- В cookie — случайный токен, здесь — только его sha256. Отзыв выборочный (FR-AU-7).
CREATE TABLE IF NOT EXISTS auth_sessions (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         bigint NOT NULL REFERENCES users,
    token_hash      bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    access_link_id  bigint REFERENCES access_links,   -- заполнено, если вход по ссылке
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_seen_at    timestamptz NOT NULL DEFAULT now(), -- обновляется не чаще раза в минуту
    expires_at      timestamptz NOT NULL,             -- абсолютный срок жизни
    revoked_at      timestamptz,
    revoked_by      bigint REFERENCES users,          -- NULL — отозвана системой
    revoke_reason   text,
    ip              inet,
    user_agent      text,
    CONSTRAINT auth_sessions_revoke_ck CHECK (
        (revoked_at IS NULL AND revoked_by IS NULL AND revoke_reason IS NULL)
        OR (revoked_at IS NOT NULL AND revoke_reason IS NOT NULL AND revoke_reason IN
            ('logout', 'user', 'admin', 'manager', 'password_change', 'user_blocked')))
);
CREATE INDEX IF NOT EXISTS auth_sessions_user_idx ON auth_sessions (user_id);

-- =====================================================================
-- Попытки
-- =====================================================================

CREATE TABLE IF NOT EXISTS attempts (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assignment_id        bigint NOT NULL REFERENCES assignments,
    number               smallint NOT NULL CHECK (number >= 1),
    access_link_id       bigint UNIQUE,                    -- попытка по одноразовой ссылке
    status               text NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'finished')),
    started_at           timestamptz NOT NULL DEFAULT now(),
    deadline_at          timestamptz NOT NULL,             -- min(старт + лимит, срок назначения)
    finished_at          timestamptz,
    finish_reason        text CHECK (finish_reason IN ('user', 'timeout', 'admin')),
    score                numeric(10,2),
    max_score            numeric(10,2),
    percent              numeric(5,2),
    passed               boolean,
    examinee_position    text,                             -- на момент старта (FR-CL-8)
    examinee_department  text,
    annulled_at          timestamptz,                      -- аннулирование (FR-AN-1)
    annulled_by          bigint REFERENCES users,
    annul_reason         text,
    CONSTRAINT attempts_number_uq UNIQUE (assignment_id, number),          -- FR-AC-7
    CONSTRAINT attempts_link_assignment_fk FOREIGN KEY (access_link_id, assignment_id)
        REFERENCES access_links (id, assignment_id),
    CHECK (deadline_at > started_at),
    CONSTRAINT attempts_status_ck CHECK (
        (status = 'in_progress' AND finished_at IS NULL AND finish_reason IS NULL
            AND score IS NULL AND max_score IS NULL AND percent IS NULL AND passed IS NULL)
        OR (status = 'finished' AND finished_at IS NOT NULL AND finish_reason IS NOT NULL
            AND score IS NOT NULL AND max_score IS NOT NULL AND percent IS NOT NULL AND passed IS NOT NULL)
    ),
    CONSTRAINT attempts_annul_ck CHECK (
        (annulled_at IS NULL AND annulled_by IS NULL AND annul_reason IS NULL)
        OR (annulled_at IS NOT NULL AND annulled_by IS NOT NULL
            AND annul_reason IS NOT NULL AND btrim(annul_reason) <> ''
            AND status = 'finished')
    )
);
-- Не больше одной незавершённой попытки на назначение (FR-AC-7).
CREATE UNIQUE INDEX IF NOT EXISTS attempts_one_active_uq ON attempts (assignment_id) WHERE status = 'in_progress';
-- Для фоновой задачи автозавершения (FR-AT-6).
CREATE INDEX IF NOT EXISTS attempts_deadline_idx ON attempts (deadline_at) WHERE status = 'in_progress';
CREATE INDEX IF NOT EXISTS attempts_finished_idx ON attempts (finished_at);

-- Вопросы попытки и текущий ответ на каждый (история изменений — в attempt_events).
CREATE TABLE IF NOT EXISTS attempt_questions (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attempt_id           bigint NOT NULL REFERENCES attempts,
    position             smallint NOT NULL CHECK (position >= 1),
    question_id          bigint NOT NULL REFERENCES questions,
    option_order         bigint[] NOT NULL,   -- ID вариантов в порядке показа
    option_keys          text[] NOT NULL,     -- ключи попытки, параллельно option_order (FR-AC-4)
    status               text NOT NULL DEFAULT 'not_issued'
                         CHECK (status IN ('not_issued', 'issued', 'answered', 'skipped')),
    issued_at            timestamptz,
    flagged              boolean NOT NULL DEFAULT false,
    last_seq             integer NOT NULL DEFAULT 0,   -- FR-AC-5
    selected_option_ids  bigint[],
    answered_at          timestamptz,
    answer_lang          text CHECK (answer_lang IN ('ru', 'kk')),   -- на каком языке был показан вопрос при ответе (FR-LANG-7)
    score                numeric(8,2),
    UNIQUE (attempt_id, position),
    CONSTRAINT attempt_questions_no_repeat_uq UNIQUE (attempt_id, question_id),   -- FR-T-5
    CHECK (cardinality(option_order) >= 2 AND cardinality(option_order) = cardinality(option_keys)),
    CHECK (status = 'not_issued' OR issued_at IS NOT NULL),
    CONSTRAINT attempt_questions_answered_ck CHECK (status <> 'answered'
        OR (selected_option_ids IS NOT NULL AND answered_at IS NOT NULL AND answer_lang IS NOT NULL)),
    CONSTRAINT attempt_questions_selected_ck CHECK (selected_option_ids IS NULL OR selected_option_ids <@ option_order)
);
CREATE INDEX IF NOT EXISTS attempt_questions_question_idx ON attempt_questions (question_id);

-- Журнал событий попытки: только добавление (права ролей), секция на календарный год (FR-AC-9, FR-AC-12).
-- Секции на следующие годы и удаление старых — утилита обслуживания (FR-AC-13).
CREATE TABLE IF NOT EXISTS attempt_events (
    id                   bigserial NOT NULL,
    attempt_id           bigint NOT NULL REFERENCES attempts,
    attempt_question_id  bigint REFERENCES attempt_questions,
    type                 text NOT NULL CHECK (type IN ('start', 'issue', 'reopen', 'answer', 'skip',
                                                       'flag', 'unflag', 'finish', 'timeout', 'admin_finish')),
    payload              jsonb NOT NULL DEFAULT '{}',
    seq                  integer,
    created_at           timestamptz NOT NULL DEFAULT now(),
    ip                   inet,
    user_agent           text,
    session_id           bigint,                -- auth_sessions.id; без внешнего ключа, как и всё в журнале
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

CREATE TABLE IF NOT EXISTS attempt_events_2026 PARTITION OF attempt_events
    FOR VALUES FROM ('2026-01-01 00:00:00+00') TO ('2027-01-01 00:00:00+00');
CREATE TABLE IF NOT EXISTS attempt_events_2027 PARTITION OF attempt_events
    FOR VALUES FROM ('2027-01-01 00:00:00+00') TO ('2028-01-01 00:00:00+00');
CREATE TABLE IF NOT EXISTS attempt_events_2028 PARTITION OF attempt_events
    FOR VALUES FROM ('2028-01-01 00:00:00+00') TO ('2029-01-01 00:00:00+00');
CREATE TABLE IF NOT EXISTS attempt_events_2029 PARTITION OF attempt_events
    FOR VALUES FROM ('2029-01-01 00:00:00+00') TO ('2030-01-01 00:00:00+00');
-- Защитная секция: ловит события, если секцию года не создали вовремя (должна оставаться пустой).
CREATE TABLE IF NOT EXISTS attempt_events_default PARTITION OF attempt_events DEFAULT;

CREATE INDEX IF NOT EXISTS attempt_events_attempt_idx ON attempt_events (attempt_id, created_at);

-- История аннулирований и их отмен, хранится бессрочно (FR-AN-2).
CREATE TABLE IF NOT EXISTS attempt_annulments (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attempt_id  bigint NOT NULL REFERENCES attempts,
    action      text NOT NULL CHECK (action IN ('annul', 'restore')),
    reason      text NOT NULL CHECK (btrim(reason) <> ''),
    user_id     bigint NOT NULL REFERENCES users,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS attempt_annulments_attempt_idx ON attempt_annulments (attempt_id);

-- =====================================================================
-- Сертификаты (FR-RE-6)
-- =====================================================================

CREATE TABLE IF NOT EXISTS certificates (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    number      text NOT NULL UNIQUE,
    attempt_id  bigint NOT NULL UNIQUE REFERENCES attempts,
    issued_at   timestamptz NOT NULL DEFAULT now(),
    revoked_at  timestamptz          -- выставляется при аннулировании попытки, снимается при отмене
);

-- Счётчик номеров сертификатов по годам: UPDATE ... RETURNING в транзакции выдачи.
CREATE TABLE IF NOT EXISTS certificate_counters (
    year        smallint PRIMARY KEY,
    last_value  integer NOT NULL DEFAULT 0 CHECK (last_value >= 0)
);

-- =====================================================================
-- Журналы и настройки
-- =====================================================================

-- Просмотры и выгрузки отчётов (FR-RA-3).
CREATE TABLE IF NOT EXISTS report_access_log (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users,
    report_type  text NOT NULL,
    params       jsonb NOT NULL DEFAULT '{}',
    format       text NOT NULL CHECK (format IN ('screen', 'pdf', 'xlsx')),
    ip           inet,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS report_access_log_user_idx ON report_access_log (user_id, created_at);

-- Журнал действий (FR-AUD-1), в том числе смены статуса вопросов (FR-Q-10).
CREATE TABLE IF NOT EXISTS audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint REFERENCES users,
    action      text NOT NULL,
    entity      text NOT NULL,
    entity_id   bigint,
    ip          inet,
    diff        jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS audit_log_entity_idx ON audit_log (entity, entity_id);
CREATE INDEX IF NOT EXISTS audit_log_created_idx ON audit_log (created_at);

-- Настройки системы (FR-AUD-2).
CREATE TABLE IF NOT EXISTS settings (
    key         text PRIMARY KEY,
    value       jsonb NOT NULL,
    updated_by  bigint REFERENCES users,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

INSERT INTO settings (key, value) VALUES
    ('default_time_zone',          '"Asia/Almaty"'),     -- FR-AS-2, UTC+5
    ('deadline_grace_seconds',     '2'),                 -- FR-AC-3
    ('session_idle_minutes',       '480'),               -- FR-AU-2: без активности
    ('session_max_hours',          '168'),               -- FR-AU-2: абсолютный срок
    ('password_min_length',        '10'),                -- FR-AU-1
    ('generated_password_length',  '10'),                -- FR-CL-7
    ('login_max_failures',         '5'),                 -- FR-AU-4: после скольких неудач блокировка
    ('login_lock_minutes_max',     '15'),                -- FR-AU-4: блокировка 1, 2, 4, 8, 15 минут
    ('event_log_retention_years',  '3'),                 -- FR-AC-12
    ('import_file_retention_days', '90'),                -- FR-IMP-7
    ('export_retention_hours',     '24'),                -- FR-RE-4
    ('image_max_bytes',            '5242880'),           -- FR-IMG-3
    ('image_max_width',            '1600'),              -- FR-IMG-5
    ('certificate_number_format',  '"{year}-{seq:06}"'), -- FR-RE-6
    ('organizer_requisites',       '{}')                 -- FR-RE-7: название, реквизиты, ID картинки логотипа
ON CONFLICT (key) DO NOTHING;   -- повторный запуск не затирает изменённые настройки

-- =====================================================================
-- Права роли API (DB_SCHEMA.md, разд. 6)
-- =====================================================================
-- Роль ts_app создаётся при развёртывании (deploy/postgres/init-roles.sh), не миграцией.
-- Миграции выполняются под суперпользователем — владельцем базы и схемы. Каждая следующая миграция, создающая таблицу, выдаёт права сама.
-- GRANT идемпотентен: повторная выдача ничего не меняет (NFR-M-2b).

-- Чтение — всех таблиц, включая schema_migrations (API сверяет версию схемы при старте).
GRANT SELECT ON ALL TABLES IN SCHEMA public TO ts_app;

-- Рабочие таблицы: полный набор DML.
GRANT INSERT, UPDATE, DELETE ON
    users, login_failures, user_roles, clients, user_clients, examinees, projects,
    software, software_versions, topics, imports, questions, answer_options,
    images, image_blobs, question_images, client_question_exclusions,
    tests, test_rules, assignments, access_links, auth_sessions,
    attempts, attempt_questions, certificates, certificate_counters, settings
TO ts_app;

-- Журналы: только добавление. Так «только добавление» обеспечено без триггеров (FR-AC-9).
GRANT INSERT ON
    attempt_events, attempt_annulments, examinee_job_history, audit_log, report_access_log
TO ts_app;
GRANT USAGE ON SEQUENCE attempt_events_id_seq TO ts_app;
