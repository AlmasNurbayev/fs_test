# Развёртывание на сервере

Инструкция для рабочей машины: запуск через Docker Compose на готовых образах из Docker Hub, TLS на reverse proxy, первый вход, обновление, откат, бэкап и обслуживание. На сервере ничего не собирается.

## Как устроено

```text
браузер ──HTTPS──▶ reverse proxy хоста (TLS, PUBLIC_URL)
                     │ http://127.0.0.1:WEB_PORT
                     ▼
                   web (nginx: статика, CSP, прокси /api и /healthz)
                     │ сеть compose
                     ▼
                   api ──▶ postgres (данные в deploy/_volume_pg)
                   migrate (накатывает миграции и завершается перед стартом api)
```

| Сервис | Образ | Что делает |
|---|---|---|
| `postgres` | `postgres:19.0` | База. Наружу не публикуется. Роль `ts_app` создаётся при первом запуске (`postgres/init-roles.sh`), настройки — `postgres/postgresql.conf` |
| `migrate` | `almasnurbayev/fs_test_backend` | `migrate up` под суперпользователем `postgres`, затем завершается |
| `api` | `almasnurbayev/fs_test_backend` | API под ролью `ts_app`; не стартует, если схема базы не совпадает с версией образа (NFR-M-2). В образе есть Typst для PDF |
| `web` | `almasnurbayev/fs_test_web` | nginx: админка `/admin/`, интерфейс тестируемого `/`, прокси `/api`. Слушает только `127.0.0.1:WEB_PORT` |

Наружу открыт только reverse proxy. API и PostgreSQL доступны лишь внутри сети compose.

### Что внутри контейнеров

**`postgres`** — официальный образ `postgres:19.0` (Debian), процесс PostgreSQL от пользователя `postgres`. Версия закреплена до минорной: `docker compose pull` не обновит PostgreSQL сам (обновление — в п. 7).

| Путь в контейнере | Откуда | Что это |
|---|---|---|
| `/var/lib/postgresql` | `deploy/_volume_pg` | Все данные базы `fs_test`, в том числе картинки вопросов. Файлы создаёт контейнер, на хосте они принадлежат пользователю postgres из образа — удалять через `sudo` |
| `/etc/postgresql/postgresql.conf` | `deploy/postgres/postgresql.conf`, только чтение | Настройки сервера: память, пояс сеансов UTC, время в логах — Asia/Almaty |
| `/docker-entrypoint-initdb.d/10-roles.sh` | `deploy/postgres/init-roles.sh`, только чтение | Создаёт роль `ts_app` и запрещает ей создавать объекты. Выполняется только при первом запуске, на пустой папке данных |

Роли: `postgres` — суперпользователь, владелец базы и схемы (миграции, `eventlog`, бэкап); `ts_app` — API, без права создавать объекты, журналы — только чтение и добавление. Порт 5432 — только внутри сети compose. Внутри есть `psql`, `pg_dump`, `pg_restore`: через них делаются бэкап и ручные запросы (`docker compose exec postgres psql -U postgres -d fs_test`).

**`api` и `migrate`** — один образ `almasnurbayev/fs_test_backend` на базе `gcr.io/distroless/static-debian13`. В нём нет оболочки, пакетного менеджера, `curl` и `wget`: только статические бинарники. Процесс работает от пользователя `nonroot`.

| Файл | Что это |
|---|---|
| `/usr/local/bin/api` | API (точка входа образа). Подкоманды: `healthcheck` — проверка для compose, `create-admin` — запасной администратор |
| `/usr/local/bin/migrate` | Миграции; SQL встроен в бинарник. Сервис `migrate` запускает `migrate up` |
| `/usr/local/bin/eventlog` | Обслуживание секций журнала событий (п. 9) |
| `/usr/local/bin/typst` | Typst CLI 0.15 для PDF. Шаблоны и шрифты (DejaVu Sans с казахскими буквами) встроены в `api`, системные шрифты не нужны |

Что делает процесс `api`:

- слушает `:8080` внутри сети compose; наружу порт не публикуется;
- в фоне каждые 10 секунд завершает попытки, у которых вышло время;
- PDF собирает, запуская `typst`: не больше 4 одновременно, не дольше 20 секунд на документ;
- временные файлы — в `/tmp/fs_test` внутри контейнера: исходники импорта до подтверждения предпросмотра и рабочие файлы PDF. Том для них не нужен: файлы живут минуты и удаляются сами, при пересоздании контейнера пропадают — это не данные;
- при остановке перестаёт принимать запросы и до 30 секунд даёт закончиться уже идущим; compose ждёт его 35 секунд (`stop_grace_period`), а не 10 по умолчанию.

Контейнер `migrate` не работает постоянно: он накатывает миграции при каждом `docker compose up` и завершается с кодом 0. Тот же образ через `docker compose run --rm --entrypoint ... migrate` запускает `migrate` и `eventlog` вручную: у сервиса `migrate` уже задан `DATABASE_URL` суперпользователя.

**`web`** — образ `almasnurbayev/fs_test_web` на базе `nginxinc/nginx-unprivileged:1.31-alpine`: nginx от непривилегированного пользователя, слушает `8080`.

| Путь в контейнере | Что это |
|---|---|
| `/usr/share/nginx/html/index.html` | Интерфейс тестируемого (`PUBLIC_URL/`) |
| `/usr/share/nginx/html/admin/index.html` | Админка (`PUBLIC_URL/admin/`) |
| `/usr/share/nginx/html/assets/` | Собранные JS и CSS обеих частей; имена с хешем, кешируются браузером на год |
| `/etc/nginx/conf.d/default.conf` | Конфигурация сайта: статика, прокси `/api/` и `/healthz` на `api:8080`, тело запроса до 210 МБ (ZIP импорта до 200 МБ), таймаут ответа API 120 секунд |
| `/etc/nginx/fs-html.conf`, `/etc/nginx/fs-security-headers.conf` | Строгая CSP и заголовки безопасности статики; заголовки ответов API ставит сам API |

Всё встроено в образ при сборке в CI (исходники — `deploy/web/`), на сервер ничего не монтируется. Пакеты Alpine в образе есть, в том числе `wget`: через него проверяется `/readyz` (п. 5).

Данные хранятся только в `deploy/_volume_pg`. Контейнеры `api`, `migrate` и `web` можно удалять и пересоздавать без потерь.

## 1. Что нужно на сервере

- Linux x86-64 с Docker Engine и плагином Compose v2 (`docker compose version`).
- Память: от 2 ГБ на всю систему; PostgreSQL настроен на `shared_buffers = 256MB`. Диск — под базу (картинки вопросов хранятся в ней) и бэкапы.
- Доменное имя и reverse proxy с TLS: Caddy или nginx хоста (п. 4).
- Исходящий доступ к Docker Hub, чтобы скачать образы.

Часовой пояс сервера не важен: метки времени в базе и API — в UTC, время в логах контейнеров — Asia/Almaty.

## 2. Файлы

Нужна папка `deploy/` из репозитория: `docker-compose.yml`, `.env.example`, `backup.sh` и `postgres/` (`init-roles.sh`, `postgresql.conf`). Папка `deploy/web/` на сервере не нужна: её конфигурация встроена в образ `web`.

Проще всего клонировать репозиторий:

```bash
git clone https://github.com/AlmasNurbayev/fs_test.git /opt/fs_test
```

```bash
cd /opt/fs_test/deploy
```

Дальше все команды — из этой папки.

## 3. Настройки (`.env`)

```bash
cp .env.example .env
```

```bash
chmod 600 .env
```

Заполните `.env`:

| Переменная | Что указать |
|---|---|
| `APP_VERSION` | Версия образов **без «v»**: git-тег `v0.1.0` → образ `0.1.0`. Так CI тегирует образы (`docker/metadata-action`, шаблон `{{version}}`). `latest` не используйте: с ним не откатиться на прежнюю версию |
| `POSTGRES_ROOT_PASSWORD` | Пароль суперпользователя `postgres` (миграции, обслуживание, бэкап) |
| `POSTGRES_APP_PASSWORD` | Пароль роли `ts_app` (API) |
| `PUBLIC_URL` | Адрес системы так, как его видит пользователь: `https://test.example.kz`, без `/` в конце. По нему строятся ссылки для тестируемых и проверяется `Origin` изменяющих запросов: при несовпадении API их отклоняет |
| `WEB_PORT` | Порт nginx на `127.0.0.1`, на который проксирует reverse proxy. По умолчанию `8080` |
| `COOKIE_SECURE` | `true`. `false` — только если система открыта по http, на рабочем сервере так не делают |
| `LOG_LEVEL` | `info` |
| `TRUSTED_PROXIES` | Оставьте пустым: API доверяет `X-Forwarded-For` от частных сетей Docker, откуда к нему ходит nginx сервиса `web` |
| `INITIAL_ADMIN_LOGIN`, `INITIAL_ADMIN_NAME`, `INITIAL_ADMIN_PASSWORD` | Первый администратор (п. 6). Пароль — не короче 10 символов |

Пароли PostgreSQL входят в адрес подключения, поэтому в них — **только латинские буквы и цифры**. Сгенерировать:

```bash
openssl rand -hex 24
```

Пароли PostgreSQL применяются только при первом запуске, на пустой папке `_volume_pg`. Потом смена значения в `.env` пароль в базе не меняет: его меняют в самой базе (`ALTER ROLE`) и затем в `.env`.

## 4. Reverse proxy с TLS

Прокси принимает HTTPS на адресе `PUBLIC_URL` и передаёт всё на `http://127.0.0.1:WEB_PORT`. Требования:

- передавать `Host` и `X-Forwarded-For`;
- тело запроса — до 210 МБ (ZIP импорта до 200 МБ, FR-IMP-8), таймаут ответа — от 120 секунд (импорт и большие выгрузки);
- не переписывать заголовки `Origin` и `Cookie`.

**Caddy** (сертификат Let's Encrypt выпускается сам), `/etc/caddy/Caddyfile`:

```text
test.example.kz {
	request_body {
		max_size 60MB
	}
	reverse_proxy 127.0.0.1:8080 {
		transport http {
			read_timeout 120s
		}
	}
}
```

**nginx хоста** (сертификат — certbot или свой):

```nginx
server {
    listen 443 ssl;
    http2 on;
    server_name test.example.kz;

    ssl_certificate     /etc/letsencrypt/live/test.example.kz/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/test.example.kz/privkey.pem;

    client_max_body_size 210m;
    add_header Strict-Transport-Security "max-age=31536000" always;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_read_timeout 120s;
    }
}

server {
    listen 80;
    server_name test.example.kz;
    return 301 https://$host$request_uri;
}
```

## 5. Запуск

```bash
docker compose pull
```

```bash
docker compose up -d
```

Порядок старта задан в compose: `postgres` (ждёт готовности) → `migrate` (накатывает миграции и завершается) → `api` (ждёт healthcheck) → `web`. Проверка:

```bash
docker compose ps -a
```

`postgres`, `api` и `web` должны быть `Up (healthy)`, `migrate` — `Exited (0)`. Если что-то не так:

```bash
docker compose logs migrate api
```

Проверка готовности API изнутри сети compose: `ok` — всё в порядке, `degraded` — есть замечания (например, не хватает секций журнала событий, п. 9):

```bash
docker compose exec web wget -qO- http://api:8080/readyz
```

Проверка снаружи, через reverse proxy:

```bash
curl -fsS https://test.example.kz/healthz
```

## 6. Первый вход

1. Откройте `PUBLIC_URL/admin/` и войдите как `INITIAL_ADMIN_LOGIN` с паролем `INITIAL_ADMIN_PASSWORD`. Система сразу потребует сменить пароль (FR-AU-8).
2. Уберите пароль первого администратора из `.env` (оставьте `INITIAL_ADMIN_PASSWORD=` пустым) и пересоздайте контейнер API, чтобы переменная пропала из его окружения:

   ```bash
   docker compose up -d api
   ```

   Пока в базе есть активный администратор, эти переменные ни на что не влияют.
3. В разделе «Настройки» заполните реквизиты и логотип организатора: они выводятся в каждом PDF и в шапке админки.
4. Заведите пользователей (менеджеров) в разделе «Пользователи».

Если доступ администратора потерян, запасного создаёт команда (пароль сгенерируется и выведется один раз, при входе его нужно сменить):

```bash
docker compose exec api /usr/local/bin/api create-admin -login admin2 -name "Иванов Иван"
```

Интерфейс тестируемого — `PUBLIC_URL/`. Ссылки для тестируемых строятся от `PUBLIC_URL`.

## 7. Обновление

1. Сделайте бэкап (`./backup.sh`, п. 8) — миграции новой версии могут менять схему.
2. Поменяйте `APP_VERSION` в `.env` на новую версию (без «v»).
3. Скачайте образы и перезапустите:

   ```bash
   docker compose pull
   ```

   ```bash
   docker compose up -d
   ```

   `migrate` накатит новые миграции, затем перезапустятся `api` и `web`. Во время перезапуска API (несколько секунд) система недоступна; идущие запросы API завершает (NFR-R-3). Обновляйте, когда нет активных тестирований: тестируемый увидит ошибку сети и повторит ответ, ответы не теряются (NFR-R-1), но таймер попытки идёт.
4. Проверьте `docker compose ps -a` и `/readyz` (п. 5).

### Обновление PostgreSQL

Минорная версия (19.0 → 19.1) — исправления ошибок, формат данных не меняется, дамп не нужен. Новая версия закрепляется в репозитории (`docker-compose.yml`, `deploy/docker-compose.yml` и скрипты тестов в `scripts/`) и приходит вместе с обновлением системы. На сервере: бэкап (п. 8), новый тег в `deploy/docker-compose.yml`, затем `docker compose pull postgres` и `docker compose up -d postgres`. Переход на другую мажорную версию (20) — только через `pg_dump` и восстановление в новый кластер.

### Откат

Если новая версия не накатывала миграций, достаточно вернуть прежний `APP_VERSION` и выполнить `docker compose up -d`. Если накатывала — старый API не запустится: версия схемы базы не совпадёт со встроенной в него (NFR-M-2). Тогда два пути:

- **Откатить миграции** образом **новой** версии, до номера последней миграции старой (номер — по именам файлов в `migrations/` этой версии), затем вернуть `APP_VERSION`:

  ```bash
  docker compose run --rm --entrypoint /usr/local/bin/migrate migrate goto 4
  ```

  Откат миграции может удалить данные, появившиеся в новой версии.
- **Восстановить бэкап**, сделанный перед обновлением (п. 8), и вернуть `APP_VERSION`. Всё, что было сделано после бэкапа, пропадёт.

Текущая версия схемы:

```bash
docker compose run --rm --entrypoint /usr/local/bin/migrate migrate version
```

## 8. Бэкап и восстановление

Картинки вопросов хранятся в базе, поэтому бэкап базы — это бэкап всех данных (NFR-R-2). Временные файлы импорта в бэкап не входят. Отдельно храните `deploy/.env`: в нём пароли.

### Бэкап

Скрипт [backup.sh](../deploy/backup.sh) делает дамп в сжатом формате PostgreSQL без остановки системы и сразу проверяет его восстановлением:

```bash
./backup.sh
```

1. `pg_dump` пишет дамп в `deploy/backup/`.
2. Дамп целиком восстанавливается во временную базу `fs_test_verify` того же сервера, в ней проверяется версия схемы, затем база удаляется. Рабочая база не меняется.
3. Только после успешной проверки файл получает имя `fs_test_ДАТА_ВРЕМЯ.dump` и удаляются бэкапы старше 30 дней.

Если что-то не так, скрипт завершается с ошибкой, прежние бэкапы остаются, а непрошедший дамп сохраняется с суффиксом `.failed` (только последний). На время проверки нужно свободное место на диске размером с базу, не считая самого дампа. Дампы доступны только тому, кто запускал скрипт: в них персональные данные, хеши паролей и правильные ответы.

Другая папка и срок хранения задаются переменными `BACKUP_DIR` и `BACKUP_KEEP_DAYS`.

Ежедневно по cron, `crontab -e` (пользователь должен иметь право запускать `docker compose`):

```text
30 2 * * * cd /opt/fs_test/deploy && mkdir -p backup && ./backup.sh >> backup/backup.log 2>&1
```

Уведомлений о сбое система не шлёт: периодически смотрите `backup/backup.log` и дату последнего дампа.

Копируйте дампы и на другую машину или в хранилище: бэкап на том же диске не спасёт от потери сервера. Проверить копию:

```bash
./backup.sh verify /путь/к/fs_test_2026-12-19_023000.dump
```

### Восстановление

Восстановление — на пустую базу. Роль `ts_app` в дамп не входит, её создаёт `init-roles.sh` при первом запуске PostgreSQL на пустой папке; права на таблицы в дампе есть.

Если система ещё работает, сначала проверьте выбранный дамп: `./backup.sh verify ФАЙЛ`.

1. Остановите систему и уберите старые данные:

   ```bash
   docker compose down
   ```

   ```bash
   sudo mv _volume_pg _volume_pg.old
   ```

2. Запустите только PostgreSQL — он создаст пустую базу `fs_test` и роль `ts_app` с паролями из `.env`:

   ```bash
   docker compose up -d --wait postgres
   ```

3. Восстановите дамп:

   ```bash
   docker compose exec -T postgres pg_restore -U postgres -d fs_test --exit-on-error < backup/fs_test_2026-12-19_023000.dump
   ```

4. Запустите остальное. `APP_VERSION` должен быть той версии, при которой сделан дамп, или новее — `migrate` докатит недостающие миграции:

   ```bash
   docker compose up -d
   ```

5. Проверьте вход и `/readyz`. Когда всё в порядке, удалите `_volume_pg.old` (`sudo rm -rf _volume_pg.old`).

## 9. Обслуживание журнала событий

Журнал событий попыток разбит на секции по годам. Раз в месяц утилита `eventlog` создаёт секции на 3 года вперёд и удаляет те, что старше срока хранения (настройка `event_log_retention_years`, по умолчанию 3 года); попытки и результаты не трогает (FR-AC-13). Сначала пробный запуск:

```bash
docker compose run --rm --entrypoint /usr/local/bin/eventlog migrate --dry-run
```

Потом по cron, первого числа каждого месяца:

```text
0 3 1 * * cd /opt/fs_test/deploy && docker compose run --rm -T --entrypoint /usr/local/bin/eventlog migrate
```

Если утилиту не запускать, `/readyz` за 30 дней до конца года начнёт отвечать `degraded`, а API напишет предупреждение в лог при старте.

## 10. Логи и диагностика

- Логи API — JSON в stdout, с `request_id`; nginx передаёт его в API заголовком `X-Request-Id`:

  ```bash
  docker compose logs -f --since 1h api
  ```

- Логи Docker по умолчанию не ограничены по размеру. Задайте ротацию в `/etc/docker/daemon.json` и перезапустите Docker:

  ```json
  { "log-driver": "local", "log-opts": { "max-size": "20m", "max-file": "5" } }
  ```

- Настройки PostgreSQL — в `postgres/postgresql.conf`; `shared_buffers` — около 25 % памяти, отданной базе. После правки:

  ```bash
  docker compose restart postgres
  ```

## Что не делать

- Не открывайте порты `api` и `postgres` наружу и не публикуйте `web` на `0.0.0.0`: защита от CSRF, лимиты и TLS рассчитаны на работу за reverse proxy.
- Не ставьте `APP_VERSION=latest`: обновление случится при любом `pull`, без бэкапа, и откатиться будет не на что.
- Не удаляйте `_volume_pg` без свежего бэкапа: это все данные системы.
- Не правьте схему базы вручную: API сверяет версию схемы и не стартует при пометке dirty.
