# Схема базы данных

Версия 3 · соответствует требованиям v0.26 · 06.12.2026

Схема описана миграцией [`migrations/000001_init.up.sql`](../migrations/000001_init.up.sql) (откат — [`000001_init.down.sql`](../migrations/000001_init.down.sql)). Этот документ объясняет устройство схемы и решения; источник истины по колонкам — сама миграция.

Миграция проверена на PostgreSQL 19.0:
- накатывается и откатывается без ошибок;
- на тестовых данных проверено 29 срабатываний ограничений — каждое по имени ограничения (владелец материала, тема импорта, клиент теста и назначения, одна активная попытка, повтор вопроса, варианты ответа, статусы и аннулирование попытки, язык ответа, казахский перевод, отзыв сессии);
- полнотекстовый поиск находит вопрос и по русскому, и по казахскому тексту;
- запрос отбора вопросов (раздел 5) возвращает ожидаемый набор по владельцу и версии ПО;
- обслуживание секций журнала работает: создание секции 2030, отсоединение и удаление секции 2026.
- миграция идемпотентна (NFR-M-2b): повторный `up` на готовой схеме проходит без ошибок и не затирает изменённые настройки, повторный `down` — тоже.

---

## 1. Соглашения

- **Без триггеров и хранимых функций.** База охраняет данные только декларативно: внешние ключи (в том числе составные), `CHECK`, уникальные и частичные уникальные индексы, права ролей. Всё остальное — бизнес-логика в Go, покрытая тестами.
- **Ключи** — `bigint GENERATED ALWAYS AS IDENTITY`. ID темы одновременно её код (FR-PT-1a). Защита от перебора ID — проверкой прав на сервере (NFR-S-2), а не случайными ключами.
- **Время** — только `timestamptz`, в UTC. `created_at` ставит `DEFAULT now()`. `updated_at` выставляет приложение в каждом `UPDATE` (`SET ..., updated_at = now()`): в PostgreSQL нет аналога `ON UPDATE CURRENT_TIMESTAMP`, а вычисляемый столбец не может использовать `now()`. Часовой пояс назначения хранится отдельно IANA-именем (`assignments.time_zone`).
- **Перечисления** — `text` + `CHECK`, а не enum-типы: новое значение добавляется одной миграцией без блокировок.
- **Архивация** — `is_active = false`. Сущности со связями физически не удаляются.
- **Регистр** — логины, коды клиентов и проектов, названия ПО и соседних тем уникальны без учёта регистра (уникальные индексы по `lower(...)`).
- **Баллы** — `numeric`: вес вопроса `numeric(6,2)`, баллы попытки `numeric(10,2)` (частичный балл дробный).
- **Идемпотентность (NFR-M-2b).** Все объекты создаются с `IF NOT EXISTS`, начальные настройки вставляются с `ON CONFLICT DO NOTHING`, откат — `DROP ... IF EXISTS`. Ограничения объявлены внутри `CREATE TABLE`, поэтому отдельных `ADD CONSTRAINT` в первой миграции нет.
- **Имена ограничений.** Важные ограничения названы явно (`questions_topic_owner_fk`, `attempts_one_active_uq` и т. д.). Сервис переводит ошибку БД в ошибку API по имени ограничения (раздел 4).

## 2. Состав

```
Пользователи и доступ   users, user_roles, user_clients, auth_sessions, login_failures
Клиенты и сотрудники    clients, examinees, examinee_job_history
Проекты                 projects
Справочник ПО           software, software_versions
Банк вопросов           topics, questions, answer_options, images, image_blobs, question_images,
                        client_question_exclusions, imports
Тесты                   tests, test_rules
Назначения              assignments, access_links
Попытки                 attempts, attempt_questions, attempt_events (секции по годам), attempt_annulments
Сертификаты             certificates, certificate_counters
Журналы и настройки     report_access_log, audit_log, settings
```

Основные связи:

```
clients ─┬─< examinees ──< examinee_job_history
         ├─< projects ──< tests ──< test_rules >── topics
         └─< topics (owner_client_id; NULL — библиотека организатора)

topics ──< topics (parent_id)          topics ──< questions ──< answer_options
software ──< software_versions >── questions (version_from_id, version_to_id)
questions ──< question_images >── images ──< image_blobs

tests ──< assignments >── examinees     assignments ──< access_links
assignments ──< attempts ──< attempt_questions >── questions
attempts ──< attempt_events, attempt_annulments;   attempts ──○ certificates
```

## 3. Ключевые решения

### 3.1. Владелец материала (FR-OWN-*) — составными ключами

Владелец хранится в `owner_client_id` (`NULL` — библиотека организатора). Внешний ключ, у которого одна из колонок `NULL`, PostgreSQL не проверяет, поэтому рядом лежит вычисляемый столбец `owner_key = coalesce(owner_client_id, 0)`, и составные ключи идут через него:

| Правило | Как обеспечено |
|---|---|
| Подтема того же владельца, что родитель | `topics_parent_owner_fk`: `(parent_id, owner_key) → topics (id, owner_key)` |
| Вопрос того же владельца, что тема | `questions_topic_owner_fk`: `(topic_id, owner_key) → topics (id, owner_key)` |
| Тема импорта того же владельца, что выбран в форме (FR-IMP-1) | `imports_topic_owner_fk`: `(topic_id, owner_key) → topics (id, owner_key)` |
| Владелец непустой темы не меняется | те же ключи: смена владельца ломает ссылки подтем и вопросов |
| Картинка того же владельца, что вопрос | `question_images` хранит `owner_key`, оба ключа (`→ questions`, `→ images`) идут через него |
| Дубли картинок — только внутри владельца | `images_owner_sha256_uq`: `UNIQUE (owner_key, sha256)` |
| В тесте клиента X — только темы организатора и клиента X | `test_rules` хранит `client_id` (ключ на тест) и `owner_key` (ключ на тему); `CHECK (owner_key IN (0, client_id))` |

Вопросы, попадающие в попытку, берутся только по правилам теста, поэтому ограничение на правилах вместе с фильтром в запросе отбора (раздел 5) не пропускает материал чужого клиента.

### 3.2. Клиент теста и назначения (FR-AS-1)

`tests.client_id` и `assignments.client_id` — копии клиента проекта. Составные ключи `tests_project_client_fk`, `assignments_test_client_fk` и `assignments_examinee_client_fk` гарантируют, что проект, тест и сотрудник назначения принадлежат одному клиенту. Заодно отчёты по клиенту не делают лишних соединений.

### 3.3. Версии ПО (FR-PT-7, FR-Q-11, FR-T-15)

- `software_versions.sort_key = major * 10000 + minor` — сравнимый номер версии (вычисляемый столбец).
- Вопрос: `software_id`, `version_from_id` (обязательна при ПО), `version_to_id` (`NULL` — по последнюю). Составные ключи `(version_*_id, software_id)` гарантируют, что обе версии принадлежат ПО вопроса. Порядок «по ≥ с» проверяет сервис.
- Тест: необязательный `software_version_id`. Вопрос подходит, если он без ПО либо его диапазон включает версию теста.

### 3.4. Неизменяемость (FR-Q-7, FR-T-14, FR-AC-6) — в сервисе

База хранит только отметки, правила их применения — в Go:

| Что | Отметка | Кто ставит | Что сервис ещё разрешает менять |
|---|---|---|---|
| Вопрос, его варианты и картинки | `questions.first_used_at` | старт попытки, в той же транзакции: `UPDATE questions SET first_used_at = now() WHERE id = ANY($1) AND first_used_at IS NULL` | `is_active`, `version_to_id` (закрыть диапазон), тему того же владельца |
| Тест и его правила | `tests.first_assigned_at` | создание первого назначения, в той же транзакции | только `status` (кроме возврата в черновик) |
| Попытка | `attempts.status = 'finished'` | завершение | только поля аннулирования |

Все изменяющие запросы к этим таблицам проходят через репозитории, которые проверяют отметку в условии самого `UPDATE` (например, `... WHERE id = $1 AND first_used_at IS NULL`) и при нуле изменённых строк возвращают доменную ошибку. Это закрывает гонки без блокировок.

Снимков вопросов в попытках нет: попытка ссылается на сам вопрос, и это безопасно, потому что использованный вопрос неизменяем.

### 3.5. Попытка и ответы

- `attempt_questions` хранит и порядок, и текущий ответ (`selected_option_ids`, `answered_at`, `score`). Отдельной таблицы ответов нет: связь 1:1, а история изменений ответа — в журнале событий.
- `option_order` — ID вариантов в порядке показа, `option_keys` — параллельный массив ключей попытки, которые видит браузер (FR-AC-4). `attempt_questions_selected_ck` (`selected_option_ids <@ option_order`) не даёт сохранить вариант чужого вопроса.
- `attempt_questions_no_repeat_uq` — без повторов внутри попытки (FR-T-5).
- `attempts_one_active_uq` (частичный уникальный индекс) — не больше одной незавершённой попытки на назначение; вместе с `attempts_number_uq` защищает старт от гонки (FR-AC-7).
- `attempts_status_ck` и `attempts_annul_ck` — согласованность статуса, итогов и аннулирования (аннулировать можно только завершённую попытку).
- Одноразовая ссылка использована, если на неё ссылается попытка (`attempts.access_link_id`, уникально). Ключ `attempts_link_assignment_fk` гарантирует, что ссылка и попытка относятся к одному назначению.
- Статус назначения (не начат / в процессе / завершён / аннулирован / просрочен / отозван) не хранится, а вычисляется по попыткам, `ends_at` и `revoked_at`.

### 3.6. Журнал событий попытки (FR-AC-9, FR-AC-12, FR-AC-13)

- `attempt_events` секционирована `PARTITION BY RANGE (created_at)`: секции `attempt_events_2026` … `attempt_events_2029` создаёт первая миграция, плюс защитная `attempt_events_default`. Границы — по UTC.
- Первичный ключ `(id, created_at)` — ключ секционирования обязан входить в первичный ключ. Поэтому на журнал никто не ссылается внешними ключами.
- «Только добавление» обеспечено правами роли приложения (раздел 6).
- Обслуживание (утилита FR-AC-13), под суперпользователем — владельцем схемы:

  ```sql
  -- заранее, на следующий год
  CREATE TABLE attempt_events_2030 PARTITION OF attempt_events
      FOR VALUES FROM ('2030-01-01 00:00:00+00') TO ('2031-01-01 00:00:00+00');
  -- по сроку хранения
  ALTER TABLE attempt_events DETACH PARTITION attempt_events_2026;
  DROP TABLE attempt_events_2026;
  ```

  Перед созданием секции утилита проверяет, что `attempt_events_default` пуста; если нет — переносит строки в новую секцию и пишет предупреждение.

### 3.7. Картинки (разд. 7.2 требований)

- `images` — метаданные, `image_blobs` — байты оригинала и превью (`variant`). Обычные запросы к `images` не читают байты.
- Для `image_blobs.data` выставлено `STORAGE EXTERNAL`: PNG, JPEG и WebP уже сжаты, повторное сжатие только тратит CPU.

### 3.8. Казахский язык содержимого (4.3.2, FR-LANG-*)

Русский текст обязателен, казахский — необязательная колонка `*_kk` рядом с русской. Отдельной таблицы переводов нет: языков два и новых не планируется, а колонка рядом проще в запросах, импорте и проверке неизменяемости.

| Колонка | Ограничение |
|---|---|
| `questions.text_kk` | `questions_text_kk_ck`: `NULL` или непустая строка |
| `questions.explanation_kk` | `questions_explanation_kk_ck`: только при заполненном `text_kk`, непустая |
| `answer_options.text_kk` | `answer_options_text_kk_ck`: `NULL` или непустая строка |
| `tests.name_kk`, `tests.description_kk` | `tests_name_kk_ck`: `NULL` или непустая строка |
| `users.preferred_lang` | `ru` или `kk`, по умолчанию `ru` — последний выбор языка тестируемым (FR-LANG-6, FR-LANG-8) |
| `attempt_questions.answer_lang` | `ru` или `kk`; `attempt_questions_answered_ck` требует его у отвеченного вопроса (FR-LANG-7) |

- **Полнота перевода** (FR-LANG-2: казахский текст есть у вопроса и у всех его вариантов либо ни у кого) проверяет сервис при сохранении и импорте: одним `CHECK` это не выразить, а триггеры не используем.
- **Переключатель языка** (FR-LANG-6) показывается на вопросе, у которого есть `text_kk`; если в попытке нет ни одного такого вопроса — не показывается вовсе. Признак «в попытке есть перевод» считается при старте по уже отобранным вопросам.
- **Использованный вопрос** (3.4): перевод можно добавить, пока его нет (`UPDATE ... WHERE text_kk IS NULL`), но нельзя изменить или удалить (FR-LANG-4). Это часть проверки неизменяемости в репозитории.
- **Поиск:** `questions.search = to_tsvector('russian', text) || to_tsvector('simple', coalesce(text_kk, ''))`. Для казахского в PostgreSQL нет стеммера, поэтому конфигурация `simple` — поиск по точным словоформам.

### 3.9. Сертификаты (FR-RE-6)

- `certificates` — реестр: номер, попытка (одна попытка — не больше одного сертификата), `revoked_at` при аннулировании.
- Номер: `INSERT INTO certificate_counters (year) VALUES ($1) ON CONFLICT DO NOTHING`, затем `UPDATE certificate_counters SET last_value = last_value + 1 WHERE year = $1 RETURNING last_value` — в той же транзакции, что и завершение попытки; формат — настройка `certificate_number_format`.

## 4. Ошибки базы и ошибки API

Сервис распознаёт нарушения по коду SQLSTATE и имени ограничения (`pgconn.PgError.ConstraintName`):

| Ограничение | Код | Ошибка для пользователя |
|---|---|---|
| `questions_topic_owner_fk`, `topics_parent_owner_fk`, `imports_topic_owner_fk`, `question_images_*_owner_fk`, `test_rules_owner_allowed_ck`, `test_rules_topic_owner_fk` | 23503 / 23514 | материал другого владельца (FR-OWN-*) |
| `tests_project_client_fk`, `assignments_*_client_fk` | 23503 | тест, проект и сотрудник относятся к разным клиентам |
| `attempts_one_active_uq`, `attempts_number_uq` | 23505 | попытка уже начата — вернуть существующую (FR-AC-7) |
| `attempt_questions_selected_ck` | 23514 | выбранный вариант не относится к вопросу |
| `users_login_uq`, `topics_sibling_name_uq`, `projects_client_code_uq`, `clients_code_uq` | 23505 | такое значение уже есть |
| `user_clients_client_id_fkey` | 23503 | клиент не найден (привязка менеджера к клиенту) |

Остальные `CHECK` защищают от ошибок в коде и пользователю не показываются: сервис проверяет те же условия раньше и возвращает понятное сообщение.

## 5. Отбор вопросов при старте попытки

Кандидаты по всем правилам теста — одним запросом; случайный выбор N из каждого правила и исключение повторов между правилами — в Go (Fisher–Yates), затем вставка в `attempt_questions` и отметка `first_used_at` в той же транзакции, что и создание попытки.

```sql
WITH RECURSIVE rule_topics AS (
    SELECT r.id AS rule_id, r.topic_id, r.include_subtopics
    FROM test_rules r
    WHERE r.test_id = $1
  UNION ALL
    SELECT rt.rule_id, t.id, rt.include_subtopics
    FROM rule_topics rt
    JOIN topics t ON t.parent_id = rt.topic_id AND t.is_active
    WHERE rt.include_subtopics
)
SELECT rt.rule_id, q.id
FROM rule_topics rt
JOIN questions q ON q.topic_id = rt.topic_id AND q.is_active
LEFT JOIN software_versions vf ON vf.id = q.version_from_id
LEFT JOIN software_versions vt ON vt.id = q.version_to_id
WHERE (q.owner_client_id IS NULL OR q.owner_client_id = $2)          -- $2 — клиент теста (FR-OWN-2)
  AND NOT EXISTS (SELECT 1 FROM client_question_exclusions e
                  WHERE e.client_id = $2 AND e.question_id = q.id)    -- FR-Q-10
  AND (   $3::bigint IS NULL                                          -- $3 — ПО теста, $4 — sort_key версии
       OR q.software_id IS NULL
       OR (q.software_id = $3 AND vf.sort_key <= $4 AND (vt.id IS NULL OR vt.sort_key >= $4)));
```

При `avoid_repeats` (FR-T-8) сервис сначала берёт кандидатов, которые этому сотруднику ещё не выдавались (через `attempt_questions` его прошлых попыток), и добирает из остальных, если их не хватает.

## 6. Роли PostgreSQL

Роль `ts_app` создаётся при развёртывании, не миграцией, — скриптом `deploy/postgres/init-roles.sh` (он же запрещает ей создавать объекты). Права `ts_app` на таблицы выдают сами миграции: каждая, создающая таблицу, содержит `GRANT` (идемпотентен).

- **`postgres`** (суперпользователь) — владелец базы и схемы. Под ним работают бинарник миграций и утилита обслуживания журнала (DDL секций). Отдельной роли владельца нет (решение 59 в требованиях).
- **`ts_app`** — API. `SELECT, INSERT, UPDATE, DELETE` на рабочие таблицы; на журналы (`attempt_events`, `attempt_annulments`, `examinee_job_history`, `audit_log`, `report_access_log`) — только `SELECT, INSERT`. Так «только добавление» обеспечено без триггеров.

## 7. Что база не проверяет — обязанности сервиса

Каждое правило покрывается unit- или интеграционным тестом:

- неизменяемость использованного вопроса, назначавшегося теста и завершённой попытки (3.4);
- 2–10 вариантов, хотя бы один правильный, у одиночного выбора ровно один (FR-Q-4);
- «версия по» не раньше «версии с»;
- нет циклов в иерархии тем;
- назначать можно только опубликованный тест; часовой пояс назначения — существующий IANA-пояс;
- представитель клиента привязан ровно к одному клиенту;
- переходы статусов вопроса в попытке и проверка `seq` (FR-AC-2, FR-AC-5);
- сессия действительна, только если не отозвана, не истекла по `expires_at` и по сроку без активности от `last_seen_at`; `last_seen_at` обновляется не чаще раза в минуту; при смене пароля и блокировке отзываются сессии пользователя (FR-AU-2, FR-AU-7);
- обязательная смена пароля (FR-AU-8): `users.must_change_password` ставится при создании первого администратора из окружения, при создании сотрудника и сбросе чужого пароля администратором, снимается сменой пароля; пока она стоит, API пускает только к профилю, смене пароля и выходу;
- задержка входа (FR-AU-4): ключ `login_failures` — логин в нижнем регистре и IP; неудача старше 24 часов начинает счёт заново; после порога `locked_until` = 1, 2, 4… минут до `login_lock_minutes_max`; успешный вход удаляет строку;
- при изменении ролей не остаётся без активного администратора: строки администраторов блокируются `SELECT ... FOR UPDATE` в той же транзакции;
- полнота казахского перевода вопроса и вариантов; перевод использованного вопроса только добавляется (3.8, FR-LANG-2, FR-LANG-4);
- `updated_at = now()` в каждом `UPDATE`.

## 8. Что сознательно не вошло в первую миграцию

Добавляются отдельными миграциями вместе с требованиями приоритета S и C:

- `option_images` — картинки в вариантах ответа (FR-IMG-2);
- токены восстановления пароля (FR-AU-3);
- фоновые выгрузки отчётов (FR-RE-4) и e-mail-уведомления (FR-AS-3);
- справочники должностей и подразделений (FR-CL-9).

## 9. Уточнения относительно эскиза в требованиях

- Ответы хранятся в `attempt_questions`, отдельной `attempt_answers` нет.
- Связь ссылки и попытки — `attempts.access_link_id` вместо `access_links.attempt_id`.
- «Период доступности» теста из FR-T-1 не хранится в тесте: сроки задаются в назначении (FR-AS-2).
- Добавлены служебные столбцы для составных ключей: `owner_key` (темы, вопросы, картинки, `question_images`, `test_rules`), `client_id` (тесты, правила, назначения).
- Добавлены служебные таблицы: `auth_sessions` (серверные сессии входа по паролю и по ссылке, с выборочным отзывом — FR-AU-2, FR-AU-7), `login_failures` (неудачные входы по паре «логин + IP» — FR-AU-4; вместо счётчика в `users`), `certificate_counters`, `report_access_log`, `settings` с начальными значениями.
- Часовой пояс по умолчанию в настройках — `Asia/Almaty` (UTC+5).
