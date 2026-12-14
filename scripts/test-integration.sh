#!/usr/bin/env bash
# Интеграционные тесты Go на PostgreSQL 19 (NFR-M-1): поднимает временную базу с ролями
# и настройками как в docker-compose, применяет миграции под суперпользователем и запускает
# go test -tags integration под ролью приложения ts_app (тесты журнала событий — под суперпользователем). Нужны Docker и Go.
# Использование: scripts/test-integration.sh [аргументы go test]
set -euo pipefail
cd "$(dirname "$0")/.."

NAME="fs_test_itest_$$"
PORT="${PORT:-55433}"
MIGRATE_URL="postgres://postgres:pg@127.0.0.1:${PORT}/fs_test?sslmode=disable"
APP_URL="postgres://ts_app:app@127.0.0.1:${PORT}/fs_test?sslmode=disable"

docker run -d --rm --name "$NAME" \
    -e POSTGRES_PASSWORD=pg -e POSTGRES_DB=fs_test \
    -e POSTGRES_APP_PASSWORD=app \
    -v "$PWD/deploy/postgres/init-roles.sh:/docker-entrypoint-initdb.d/10-roles.sh:ro" \
    -v "$PWD/deploy/postgres/postgresql.conf:/etc/postgresql/postgresql.conf:ro" \
    --tmpfs /var/lib/postgresql \
    --shm-size=256m -p "127.0.0.1:${PORT}:5432" \
    postgres:19.0 postgres -c config_file=/etc/postgresql/postgresql.conf >/dev/null
# Данные — в tmpfs, том не создаётся; -v на случай, если он всё же появится.
trap 'docker rm -f -v "$NAME" >/dev/null 2>&1 || true' EXIT

# Во время инициализации сервер слушает только сокет, поэтому готовность проверяем по TCP.
for _ in $(seq 60); do
    docker exec "$NAME" pg_isready -h 127.0.0.1 -U postgres -d fs_test >/dev/null 2>&1 && break
    sleep 1
done

DATABASE_URL="$MIGRATE_URL" LOG_LEVEL=warn go run ./cmd/migrate up
TEST_DATABASE_URL="$APP_URL" TEST_ADMIN_DATABASE_URL="$MIGRATE_URL" go test -tags integration -count=1 "${@:-./...}"
