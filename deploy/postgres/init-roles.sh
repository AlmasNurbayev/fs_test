#!/bin/sh
# Создаёт роли ts_owner (владелец схемы, миграции) и ts_app (API) и передаёт базу ts_owner.
# Выполняется один раз при развёртывании: в docker-compose — из /docker-entrypoint-initdb.d,
# на своём сервере — вручную под суперпользователем. Повторный запуск безопасен.
#
# Переменные: POSTGRES_USER, POSTGRES_DB, TS_OWNER_PASSWORD, TS_APP_PASSWORD.
set -eu

: "${TS_OWNER_PASSWORD:?не задан TS_OWNER_PASSWORD}"
: "${TS_APP_PASSWORD:?не задан TS_APP_PASSWORD}"

psql -v ON_ERROR_STOP=1 --username "${POSTGRES_USER:-postgres}" --dbname "${POSTGRES_DB:-postgres}" \
    -v owner_pw="$TS_OWNER_PASSWORD" -v app_pw="$TS_APP_PASSWORD" -v dbname="${POSTGRES_DB:-postgres}" <<'EOSQL'
SELECT format('CREATE ROLE ts_owner LOGIN PASSWORD %L', :'owner_pw')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'ts_owner') \gexec
SELECT format('CREATE ROLE ts_app LOGIN PASSWORD %L', :'app_pw')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'ts_app') \gexec

-- Владелец базы получает права на схему public (PostgreSQL 15+: public принадлежит pg_database_owner).
ALTER DATABASE :"dbname" OWNER TO ts_owner;
-- API не создаёт объектов.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO ts_app;
EOSQL
