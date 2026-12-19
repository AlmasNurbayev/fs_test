#!/usr/bin/env bash
# Проверка бэкапа и восстановления (NFR-R-2) на postgres из deploy/docker-compose.yml:
#   1) база с данными: миграции, банк с картинками и назначения через API, одно прохождение;
#   2) бэкап скриптом deploy/backup.sh;
#   3) испорченный дамп проверку не проходит, старые бэкапы при этом не удаляются;
#   4) восстановление на пустой сервер командами из docs/DEPLOY.md (п. 8);
#   5) строки всех таблиц и права ролей совпадают с исходными, API на этой базе работает.
# Нужны Docker, Go и Typst. Данные — в tmpfs, образы не собираются. Использование: scripts/check-backup.sh
set -euo pipefail
cd "$(dirname "$0")/.."

PG_PORT="${BACKUP_PG_PORT:-55436}"
API_PORT="${BACKUP_API_PORT:-18091}"
API="http://127.0.0.1:${API_PORT}"
ORIGIN="http://localhost:${API_PORT}"
WORK="$(mktemp -d)"
API_PID=""

# Отдельный проект compose: рабочие контейнеры deploy/ на этой машине не затрагиваются.
export COMPOSE_PROJECT_NAME="fs_test_backup_$$"
export COMPOSE_FILE="$PWD/deploy/docker-compose.yml:$WORK/override.yml"
export POSTGRES_ROOT_PASSWORD=pg POSTGRES_APP_PASSWORD=app PUBLIC_URL="$ORIGIN"
export BACKUP_DIR="$WORK/backup"
cat >"$WORK/override.yml" <<EOF
services:
  postgres:
    # Вместо ./_volume_pg — tmpfs; порт нужен миграциям и API на хосте.
    volumes:
      - type: tmpfs
        target: /var/lib/postgresql
    ports: ["127.0.0.1:${PG_PORT}:5432"]
    restart: "no"
EOF

fail() { echo "ОШИБКА: $*" >&2; exit 1; }

stop_api() {
    [ -n "$API_PID" ] && kill "$API_PID" 2>/dev/null && wait "$API_PID" 2>/dev/null || true
    API_PID=""
}
cleanup() {
    stop_api
    docker compose down -v --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$WORK"
}
trap cleanup EXIT

# Если override перестанет заменять том, тест писал бы в данные deploy/ — не продолжаем.
if docker compose config postgres | grep -q '_volume_pg'; then
    fail "postgres теста использует deploy/_volume_pg вместо tmpfs"
fi

pg() { docker compose exec -T postgres "$@"; }
psql_q() { pg psql -U postgres -d fs_test -v ON_ERROR_STOP=1 -tA "$@" </dev/null; }

start_api() {
    DATABASE_URL="postgres://ts_app:app@127.0.0.1:${PG_PORT}/fs_test?sslmode=disable" \
        HTTP_ADDR="127.0.0.1:${API_PORT}" COOKIE_SECURE=false LOG_LEVEL=warn "$@" \
        "$WORK/api" >"$WORK/api.log" 2>&1 &
    API_PID=$!
    for _ in $(seq 60); do
        curl -fsS "$API/healthz" >/dev/null 2>&1 && return
        sleep 0.5
    done
    cat "$WORK/api.log"
    fail "API не запустился"
}

# request МЕТОД ПУТЬ [JSON] — запрос к API с cookie из $WORK/cookies.
request() {
    curl -fsS -X "$1" "$API/api/v1$2" -b "$WORK/cookies" -c "$WORK/cookies" \
        -H 'Content-Type: application/json' -H 'X-Requested-With: fetch' -H "Origin: $ORIGIN" \
        ${3:+--data "$3"}
}
first_id() { grep -o '"id":[0-9]*' | head -1 | cut -d: -f2; }

# Отпечаток базы: по каждой таблице (секции — по отдельности) число строк и хеш содержимого,
# затем права на объекты.
snapshot() {
    local table tables
    tables=$(psql_q -c "SELECT c.oid::regclass FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public' AND c.relkind = 'r' ORDER BY c.relname")
    for table in $tables; do
        echo "$table $(psql_q -c "SELECT count(*) || ' ' || md5(coalesce(string_agg(t::text, E'\n' ORDER BY t::text), '')) FROM $table t")"
    done
    psql_q -c "SELECT c.relname, c.relacl FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public' ORDER BY c.relname"
    psql_q -c "SELECT nspname, nspacl FROM pg_namespace WHERE nspname = 'public'"
}

echo "== база с данными"
docker compose up -d --wait postgres
DATABASE_URL="postgres://postgres:pg@127.0.0.1:${PG_PORT}/fs_test?sslmode=disable" LOG_LEVEL=warn go run ./cmd/migrate up
go build -o "$WORK/api" ./cmd/api
export LOAD_ADMIN_LOGIN=backup-admin LOAD_ADMIN_PASSWORD=backup-first-password LOAD_ADMIN_NEW_PASSWORD=backup-admin-password-2
start_api env INITIAL_ADMIN_LOGIN="$LOAD_ADMIN_LOGIN" INITIAL_ADMIN_NAME="Бэкап" INITIAL_ADMIN_PASSWORD="$LOAD_ADMIN_PASSWORD"
# Данные — тем же инструментом, что у нагрузочного теста: банк с картинками и назначения по ссылкам.
go run ./test/load/prepare -api "$API" -origin "$ORIGIN" -people 2 -bank 30 -out "$WORK/data.json"
# Прохождение: попытка, ответы и журнал событий.
token=$(sed -n 's/.*"tokens":\["\([^"]*\)".*/\1/p' "$WORK/data.json")
request POST /auth/link "{\"token\":\"$token\"}" >/dev/null
assignment=$(request GET /me/assignments | first_id)
attempt=$(request POST "/me/assignments/$assignment/attempts" '{"lang":"ru"}' | first_id)
request POST "/me/attempts/$attempt/questions/1/issue" >/dev/null
request POST "/me/attempts/$attempt/finish" >/dev/null
stop_api
for table in image_blobs attempts attempt_questions attempt_events; do
    [ "$(psql_q -c "SELECT count(*) FROM $table")" -gt 0 ] || fail "нет данных в $table: проверять восстановление не на чем"
done
snapshot >"$WORK/before.txt"
# Пустой или неполный отпечаток сделал бы сравнение ниже бессмысленным.
grep -qE '^image_blobs [1-9][0-9]* [0-9a-f]{32}$' "$WORK/before.txt" || fail "отпечаток базы пуст"

echo "== бэкап"
deploy/backup.sh
dumps=("$BACKUP_DIR"/fs_test_*.dump)
[ "${#dumps[@]}" -eq 1 ] && [ -s "${dumps[0]}" ] || fail "ожидался один дамп"
dump="${dumps[0]}"
[ "$(stat -c %a "$dump")" = 600 ] || fail "дамп доступен не только владельцу"
[ -z "$(pg psql -U postgres -tAc "SELECT 1 FROM pg_database WHERE datname = 'fs_test_verify'" </dev/null)" ] ||
    fail "временная база проверки не удалена"

echo "== испорченный дамп"
head -c "$(($(stat -c %s "$dump") / 2))" "$dump" >"$WORK/broken.dump"
if deploy/backup.sh verify "$WORK/broken.dump" >/dev/null 2>&1; then
    fail "обрезанный дамп прошёл проверку"
fi
deploy/backup.sh verify "$dump"
# Неудачный бэкап (базы нет) не должен удалять прежние, даже просроченные.
old="$BACKUP_DIR/fs_test_2000-01-01_000000.dump"
cp "$dump" "$old"
touch -d '2000-01-01' "$old"
psql_q -c 'ALTER TABLE schema_migrations RENAME TO schema_migrations_hidden' >/dev/null
if deploy/backup.sh >/dev/null 2>&1; then
    fail "бэкап без версии схемы прошёл проверку"
fi
psql_q -c 'ALTER TABLE schema_migrations_hidden RENAME TO schema_migrations' >/dev/null
[ -f "$old" ] || fail "неудачный бэкап удалил прежний"
sleep 1 # имя дампа — по секундам
deploy/backup.sh >/dev/null
[ ! -f "$old" ] || fail "просроченный дамп не удалён после успешного бэкапа"

echo "== восстановление на пустой сервер"
docker compose down -v >/dev/null 2>&1
docker compose up -d --wait postgres
pg pg_restore -U postgres -d fs_test --exit-on-error <"$dump"

echo "== сравнение"
snapshot >"$WORK/after.txt"
diff "$WORK/before.txt" "$WORK/after.txt" || fail "восстановленная база отличается от исходной"

echo "== API на восстановленной базе"
rm -f "$WORK/cookies"
start_api env
[ "$(curl -fsS "$API/readyz" | grep -o '"status":"[a-z]*"')" = '"status":"ok"' ] || fail "/readyz не ok: $(curl -s "$API/readyz")"
request POST /auth/login "{\"login\":\"$LOAD_ADMIN_LOGIN\",\"password\":\"$LOAD_ADMIN_NEW_PASSWORD\"}" >/dev/null
request GET "/attempts/$attempt" >/dev/null
echo "OK: бэкап и восстановление проверены"
