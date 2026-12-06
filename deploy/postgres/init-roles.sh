#!/bin/sh
# Создаёт роль ts_app (API) и запрещает ей создавать объекты. Владелец базы и схемы —
# суперпользователь (POSTGRES_USER), под ним работают миграции (решение 59 в требованиях).
# Выполняется один раз при развёртывании: в docker-compose — из /docker-entrypoint-initdb.d,
# на своём сервере — вручную под суперпользователем. Повторный запуск безопасен.
#
# Переменные: POSTGRES_USER, POSTGRES_DB, POSTGRES_APP_PASSWORD.
set -eu

: "${POSTGRES_APP_PASSWORD:?не задан POSTGRES_APP_PASSWORD}"

psql -v ON_ERROR_STOP=1 --username "${POSTGRES_USER:-postgres}" --dbname "${POSTGRES_DB:-postgres}" \
    -v app_pw="$POSTGRES_APP_PASSWORD" <<'EOSQL'
SELECT format('CREATE ROLE ts_app LOGIN PASSWORD %L', :'app_pw')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'ts_app') \gexec

-- API не создаёт объектов.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO ts_app;
EOSQL
