#!/usr/bin/env bash
# Нагрузочный тест прохождения (k6, NFR-P-1…3): временная база PostgreSQL 19 в Docker с
# настройками сервера, API — собранный бинарник на хосте, данные готовит test/load/prepare
# через API, тестируемых изображает k6 из образа Docker (ставить k6 не нужно).
# Порты свои (база 55435, API 18090): стенд не мешает task dev и task e2e.
#
# Использование: scripts/load.sh [тестируемых, по умолчанию 100]
# Переменные: LOAD_BANK — вопросов в основной теме (2000), LOAD_THINK — средняя пауза между
# действиями тестируемого в секундах (3), LOAD_RAMP — за сколько секунд группа открывает ссылки (30).
set -euo pipefail
cd "$(dirname "$0")/.."

PEOPLE="${1:-100}"
NAME="fs_test_load_$$"
PG_PORT="${LOAD_PG_PORT:-55435}"
API_PORT="${LOAD_API_PORT:-18090}"
API="http://127.0.0.1:${API_PORT}"
ORIGIN="http://localhost:${API_PORT}"
K6_IMAGE="grafana/k6:2.4.0"
WORK="$(mktemp -d)"
API_PID=""

cleanup() {
    [ -n "$API_PID" ] && kill "$API_PID" 2>/dev/null || true
    docker rm -f -v "$NAME" >/dev/null 2>&1 || true
    rm -rf "$WORK"
}
trap cleanup EXIT

docker run -d --rm --name "$NAME" \
    -e POSTGRES_PASSWORD=pg -e POSTGRES_DB=fs_test \
    -e POSTGRES_APP_PASSWORD=app \
    -v "$PWD/deploy/postgres/init-roles.sh:/docker-entrypoint-initdb.d/10-roles.sh:ro" \
    -v "$PWD/deploy/postgres/postgresql.conf:/etc/postgresql/postgresql.conf:ro" \
    --tmpfs /var/lib/postgresql \
    --shm-size=256m -p "127.0.0.1:${PG_PORT}:5432" \
    postgres:19.0 postgres -c config_file=/etc/postgresql/postgresql.conf >/dev/null

for _ in $(seq 60); do
    docker exec "$NAME" pg_isready -h 127.0.0.1 -U postgres -d fs_test >/dev/null 2>&1 && break
    sleep 1
done
DATABASE_URL="postgres://postgres:pg@127.0.0.1:${PG_PORT}/fs_test?sslmode=disable" LOG_LEVEL=warn go run ./cmd/migrate up

# API — собранный бинарник, как в образе, а не go run.
go build -o "$WORK/api" ./cmd/api
export LOAD_ADMIN_LOGIN=load-admin LOAD_ADMIN_PASSWORD=load-first-password LOAD_ADMIN_NEW_PASSWORD=load-admin-password-2
DATABASE_URL="postgres://ts_app:app@127.0.0.1:${PG_PORT}/fs_test?sslmode=disable" \
    HTTP_ADDR="127.0.0.1:${API_PORT}" PUBLIC_URL="$ORIGIN" COOKIE_SECURE=false LOG_LEVEL=warn \
    INITIAL_ADMIN_LOGIN="$LOAD_ADMIN_LOGIN" INITIAL_ADMIN_NAME="Нагрузка" INITIAL_ADMIN_PASSWORD="$LOAD_ADMIN_PASSWORD" \
    "$WORK/api" >"$WORK/api.log" 2>&1 &
API_PID=$!
for _ in $(seq 60); do
    curl -fsS "$API/healthz" >/dev/null 2>&1 && break
    sleep 0.5
done
curl -fsS "$API/healthz" >/dev/null || { cat "$WORK/api.log"; exit 1; }

go run ./test/load/prepare -api "$API" -origin "$ORIGIN" -people "$PEOPLE" -bank "${LOAD_BANK:-2000}" -out "$WORK/data.json"
# k6 в контейнере работает под своим пользователем: файл с токенами ему нужно прочитать.
chmod a+rx "$WORK" && chmod a+r "$WORK/data.json"
# Статистика планировщика после массовой загрузки — как её даёт autovacuum на живой базе.
docker exec "$NAME" psql -q -U postgres -d fs_test -c 'ANALYZE' >/dev/null

status=0
docker run --rm --network host \
    -v "$PWD/test/load:/load:ro" -v "$WORK:/data:ro" \
    "$K6_IMAGE" run --quiet \
    -e API="$API" -e ORIGIN="$ORIGIN" -e THINK="${LOAD_THINK:-3}" -e RAMP="${LOAD_RAMP:-30}" \
    /load/attempt.js || status=$?

if grep -q '"level":"ERROR"' "$WORK/api.log"; then
    echo "В логе API есть ошибки:"
    grep '"level":"ERROR"' "$WORK/api.log" | head -20
    status=1
fi
exit "$status"
