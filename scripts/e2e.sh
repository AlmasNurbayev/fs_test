#!/usr/bin/env bash
# E2E-тесты в браузере (Playwright, этап 8): поднимает временную базу PostgreSQL 19 в Docker,
# применяет миграции и собирает фронтенд; API (go run) и vite preview запускает сам Playwright
# (web/playwright.config.ts). Порты свои, отдельные от task dev: стенд не мешает разработке.
# Нужны Docker, Go, Node, Typst и Chromium без окна для Playwright (README, «Запуск и разработка»).
# Использование: scripts/e2e.sh [аргументы playwright test], например --headed или --ui.
set -euo pipefail
cd "$(dirname "$0")/.."

NAME="fs_test_e2e_$$"
PG_PORT="${E2E_PG_PORT:-55434}"
export E2E_API_PORT="${E2E_API_PORT:-18080}"
export E2E_WEB_PORT="${E2E_WEB_PORT:-4174}"
MIGRATE_URL="postgres://postgres:pg@127.0.0.1:${PG_PORT}/fs_test?sslmode=disable"
export E2E_DATABASE_URL="postgres://ts_app:app@127.0.0.1:${PG_PORT}/fs_test?sslmode=disable"

docker run -d --rm --name "$NAME" \
    -e POSTGRES_PASSWORD=pg -e POSTGRES_DB=fs_test \
    -e POSTGRES_APP_PASSWORD=app \
    -v "$PWD/deploy/postgres/init-roles.sh:/docker-entrypoint-initdb.d/10-roles.sh:ro" \
    -v "$PWD/deploy/postgres/postgresql.conf:/etc/postgresql/postgresql.conf:ro" \
    --tmpfs /var/lib/postgresql \
    --shm-size=256m -p "127.0.0.1:${PG_PORT}:5432" \
    postgres:19.0 postgres -c config_file=/etc/postgresql/postgresql.conf >/dev/null
FIXTURES="$(mktemp -d)"
trap 'docker rm -f -v "$NAME" >/dev/null 2>&1 || true; rm -rf "$FIXTURES"' EXIT

# Во время инициализации сервер слушает только сокет, поэтому готовность проверяем по TCP.
for _ in $(seq 60); do
    docker exec "$NAME" pg_isready -h 127.0.0.1 -U postgres -d fs_test >/dev/null 2>&1 && break
    sleep 1
done

DATABASE_URL="$MIGRATE_URL" LOG_LEVEL=warn go run ./cmd/migrate up
# Файл импорта: ZIP с книгой Excel и картинкой (test/e2e/mkimport).
export E2E_IMPORT_FILE="$FIXTURES/вопросы.zip"
go run ./test/e2e/mkimport "$E2E_IMPORT_FILE"
npm --prefix web run build >/dev/null
cd web
npx playwright test "$@"
