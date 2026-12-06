#!/usr/bin/env bash
# Проверка миграций на реальном PostgreSQL 19 (NFR-M-2, NFR-M-2b):
#   1) migrate up на чистой базе с ролями из deploy/postgres/init-roles.sh
#      и настройками сервера из deploy/postgres/postgresql.conf;
#   2) повторный накат SQL up — идемпотентность;
#   3) проверки ограничений (test/sql/schema_check.sql);
#   4) migrate down до нуля, повторный SQL down — идемпотентность;
#   5) migrate up снова — схема поднимается после отката.
# Нужны Docker и Go. Использование: scripts/check-migrations.sh
set -euo pipefail
cd "$(dirname "$0")/.."

NAME="fs_test_migcheck_$$"
PORT="${PORT:-55432}"
OWNER_URL="postgres://ts_owner:owner@127.0.0.1:${PORT}/fs_test?sslmode=disable"

docker run -d --rm --name "$NAME" \
    -e POSTGRES_PASSWORD=pg -e POSTGRES_DB=fs_test \
    -e TS_OWNER_PASSWORD=owner -e TS_APP_PASSWORD=app \
    -v "$PWD/deploy/postgres/init-roles.sh:/docker-entrypoint-initdb.d/10-roles.sh:ro" \
    -v "$PWD/deploy/postgres/postgresql.conf:/etc/postgresql/postgresql.conf:ro" \
    --shm-size=256m -p "127.0.0.1:${PORT}:5432" \
    postgres:19 postgres -c config_file=/etc/postgresql/postgresql.conf >/dev/null
trap 'docker rm -f "$NAME" >/dev/null 2>&1 || true' EXIT

# Во время инициализации сервер слушает только сокет, поэтому готовность проверяем по TCP.
for _ in $(seq 60); do
    docker exec "$NAME" pg_isready -h 127.0.0.1 -U postgres -d fs_test >/dev/null 2>&1 && break
    sleep 1
done

psql_owner() {
    docker exec -i -e PGPASSWORD=owner "$NAME" psql -h 127.0.0.1 -U ts_owner -d fs_test -v ON_ERROR_STOP=1 -q "$@"
}
migrate() { DATABASE_URL="$OWNER_URL" LOG_LEVEL=warn go run ./cmd/migrate "$@"; }

latest=$(ls migrations/*.up.sql | wc -l)

echo "== migrate up"
migrate up
echo "== повторный накат SQL up (идемпотентность)"
for f in migrations/*.up.sql; do psql_owner <"$f" 2>/dev/null; done
migrate up
echo "== проверки ограничений"
psql_owner <test/sql/schema_check.sql 2>&1 | grep -E 'FAIL|ERROR|ALL_CHECKS_PASSED' | tee /dev/stderr | grep -q ALL_CHECKS_PASSED
echo "== migrate down ${latest}"
migrate down "$latest"
echo "== повторный SQL down (идемпотентность)"
for f in $(ls -r migrations/*.down.sql); do psql_owner <"$f" 2>/dev/null; done
echo "== migrate up после отката"
migrate up
echo "OK: миграции проверены"
