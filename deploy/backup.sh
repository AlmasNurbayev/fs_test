#!/usr/bin/env bash
# Бэкап базы с проверкой восстановления (NFR-R-2). Запускается на сервере, по cron раз в сутки
# (docs/DEPLOY.md, п. 8); система при этом не останавливается.
#
#   ./backup.sh              — сделать дамп, проверить его и удалить старые
#   ./backup.sh verify ФАЙЛ  — проверить имеющийся дамп, например копию из хранилища
#
# Проверка — pg_restore всего дампа во временную базу fs_test_verify того же сервера, которая
# сразу удаляется: на это время нужно свободное место размером с базу. Дамп, не прошедший
# проверку, остаётся с суффиксом .failed (только последний), а прежние бэкапы не удаляются.
#
# Переменные: BACKUP_DIR (по умолчанию backup/ рядом со скриптом; путь — от папки скрипта),
# BACKUP_KEEP_DAYS (30). Compose берёт из своих: COMPOSE_FILE, COMPOSE_PROJECT_NAME.
set -euo pipefail

usage="использование: backup.sh [verify ФАЙЛ]"
case "${1:-}" in
    "") [ $# -eq 0 ] || { echo "$usage" >&2; exit 2; } ;;
    verify) [ $# -eq 2 ] || { echo "$usage" >&2; exit 2; } ;;
    *) echo "$usage" >&2; exit 2 ;;
esac
# Путь к проверяемому файлу задан от текущей папки — запоминаем до перехода в папку скрипта.
target=""
[ "${1:-}" = verify ] && target="$(realpath -e -- "$2")"
cd "$(dirname "$0")"

DIR="${BACKUP_DIR:-backup}"
KEEP_DAYS="${BACKUP_KEEP_DAYS:-30}"
VERIFY_DB=fs_test_verify
# В дампе — персональные данные, хеши паролей и правильные ответы: только владельцу.
umask 077
mkdir -p "$DIR"

log() { echo "$(date '+%F %T') $*"; }
# -T: без терминала (cron), ввод и вывод — потоки с дампом.
pg() { docker compose exec -T postgres "$@"; }

# Два запуска разом делили бы одну временную базу.
exec 9>"$DIR/.lock"
flock -n 9 || { log "ОШИБКА: уже идёт другой бэкап или проверка" >&2; exit 1; }

partial=""
cleanup() {
    status=$?
    pg dropdb -U postgres --if-exists --force "$VERIFY_DB" </dev/null >/dev/null 2>&1 || true
    if [ -n "$partial" ] && [ -f "$partial" ]; then
        # Хранится только последний: при ежедневных сбоях полные дампы не должны забить диск.
        rm -f "$DIR"/fs_test_*.failed
        mv "$partial" "${partial%.partial}.failed"
        log "ОШИБКА: бэкап не прошёл, файл — ${partial%.partial}.failed" >&2
    elif [ "$status" -ne 0 ]; then
        log "ОШИБКА: проверка не прошла" >&2
    fi
}
trap cleanup EXIT

verify() {
    pg dropdb -U postgres --if-exists --force "$VERIFY_DB" </dev/null
    pg createdb -U postgres -T template0 "$VERIFY_DB" </dev/null
    pg pg_restore -U postgres -d "$VERIFY_DB" --exit-on-error <"$1"
    # Восстановилась именно база системы, и миграции в ней не прерваны.
    schema=$(pg psql -U postgres -d "$VERIFY_DB" -v ON_ERROR_STOP=1 -tAc \
        'SELECT version FROM schema_migrations WHERE NOT dirty' </dev/null)
    [ -n "$schema" ] || { log "ОШИБКА: в дампе нет версии схемы или миграция прервана (dirty)" >&2; return 1; }
    log "проверка пройдена: $1, версия схемы $schema"
}

if [ -n "$target" ]; then
    verify "$target"
    exit 0
fi

file="$DIR/fs_test_$(date +%F_%H%M%S).dump"
partial="$file.partial"
pg pg_dump -U postgres -d fs_test -Fc </dev/null >"$partial"
verify "$partial"
mv "$partial" "$file"
log "бэкап готов: $file ($(du -h "$file" | cut -f1))"

# Старые удаляются только после успешного нового: при сбоях последние бэкапы остаются.
find "$DIR" -maxdepth 1 -type f -name 'fs_test_*' -mtime +"$KEEP_DAYS" -delete
