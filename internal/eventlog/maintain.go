package eventlog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// DefaultTable — защитная секция: ловит события, если секцию года не создали (FR-AC-12).
const DefaultTable = Table + "_default"

// RetentionKey — настройка срока хранения журнала в годах (FR-AC-12).
const RetentionKey = "event_log_retention_years"

// Conn — пул или соединение суперпользователя: DDL выполняется в транзакциях.
type Conn interface {
	db.DBTX
	db.TxBeginner
}

// List возвращает годовые и прочие секции журнала с границами; защитная секция не входит.
func List(ctx context.Context, q db.DBTX) ([]Partition, error) {
	rows, err := q.Query(ctx, `
		SELECT c.relname, pg_get_expr(c.relpartbound, c.oid)
		FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = $1::regclass
		ORDER BY c.relname`, Table)
	if err != nil {
		return nil, fmt.Errorf("секции журнала: %w", err)
	}
	defer rows.Close()
	var out []Partition
	for rows.Next() {
		var name, expr string
		if err := rows.Scan(&name, &expr); err != nil {
			return nil, err
		}
		if expr == "DEFAULT" {
			continue
		}
		from, to, err := ParseBound(expr)
		if err != nil {
			return nil, fmt.Errorf("секция %s: %w", name, err)
		}
		out = append(out, Partition{Name: name, From: from, To: to})
	}
	return out, rows.Err()
}

// Options — параметры обслуживания.
type Options struct {
	DryRun bool
	Ahead  int // сколько лет после текущего иметь секции заранее
	Now    func() time.Time
}

// Result — что сделано (при DryRun — что было бы сделано).
type Result struct {
	Created []int
	Dropped []string
	// Moved — сколько строк перенесено из защитной секции в созданные.
	Moved int64
}

// Retention читает срок хранения из настроек (годы, не меньше 1).
func Retention(ctx context.Context, q db.DBTX) (int, error) {
	var years int
	err := q.QueryRow(ctx, `SELECT (value #>> '{}')::int FROM settings WHERE key = $1`, RetentionKey).Scan(&years)
	if err != nil {
		return 0, fmt.Errorf("настройка %s: %w", RetentionKey, err)
	}
	if years < 1 {
		return 0, fmt.Errorf("настройка %s = %d: срок хранения не меньше одного года", RetentionKey, years)
	}
	return years, nil
}

// Maintain создаёт секции на следующие годы и удаляет устаревшие (FR-AC-13). Каждая секция —
// в своей транзакции с lock_timeout: журнал пишут постоянно, ждать блокировку долго нельзя.
// Попытки, ответы и результаты не затрагиваются.
func Maintain(ctx context.Context, c Conn, log *slog.Logger, o Options) (Result, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Ahead < 0 {
		return Result{}, errors.New("ahead не может быть отрицательным")
	}
	retention, err := Retention(ctx, c)
	if err != nil {
		return Result{}, err
	}
	parts, err := List(ctx, c)
	if err != nil {
		return Result{}, err
	}
	plan := MakePlan(o.Now(), parts, retention, o.Ahead)
	log.Info("план обслуживания журнала событий",
		"dry_run", o.DryRun, "retention_years", retention, "ahead", o.Ahead,
		"partitions", len(parts), "create", plan.Create, "drop", names(plan.Drop))

	var res Result
	for _, y := range plan.Create {
		if o.DryRun {
			log.Info("создалась бы секция", "partition", PartitionName(y), "year", y)
			res.Created = append(res.Created, y)
			continue
		}
		moved, err := createPartition(ctx, c, log, y)
		if err != nil {
			return res, fmt.Errorf("создание секции %d: %w", y, err)
		}
		res.Created = append(res.Created, y)
		res.Moved += moved
		log.Info("создана секция", "partition", PartitionName(y), "year", y, "moved_from_default", moved)
	}
	for _, p := range plan.Drop {
		if o.DryRun {
			log.Info("удалилась бы секция", "partition", p.Name, "from", p.From, "to", p.To)
			res.Dropped = append(res.Dropped, p.Name)
			continue
		}
		if err := dropPartition(ctx, c, p.Name); err != nil {
			return res, fmt.Errorf("удаление секции %s: %w", p.Name, err)
		}
		res.Dropped = append(res.Dropped, p.Name)
		log.Info("удалена секция", "partition", p.Name, "from", p.From, "to", p.To)
	}
	if len(plan.Create) == 0 && len(plan.Drop) == 0 {
		log.Info("журнал событий в порядке, делать нечего")
	}
	return res, nil
}

func names(ps []Partition) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

// boundSQL — границы года; в DDL подставляются только числа, не пользовательский текст.
func boundSQL(year int) string {
	return fmt.Sprintf("FOR VALUES FROM ('%d-01-01 00:00:00+00') TO ('%d-01-01 00:00:00+00')", year, year+1)
}

func createPartition(ctx context.Context, c Conn, log *slog.Logger, year int) (moved int64, err error) {
	name := pgx.Identifier{PartitionName(year)}.Sanitize()
	tbl := pgx.Identifier{Table}.Sanitize()
	from, to := yearStart(year), yearStart(year+1)
	err = db.InTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '10s'`); err != nil {
			return err
		}
		var inDefault int64
		if err := tx.QueryRow(ctx, `
			SELECT CASE WHEN to_regclass($1) IS NULL THEN 0 ELSE
			       (SELECT count(*) FROM attempt_events_default WHERE created_at >= $2 AND created_at < $3) END`,
			DefaultTable, from, to).Scan(&inDefault); err != nil {
			return err
		}
		if inDefault == 0 {
			_, err := tx.Exec(ctx, fmt.Sprintf("CREATE TABLE %s PARTITION OF %s %s", name, tbl, boundSQL(year)))
			return err
		}
		// Защитная секция уже приняла события этого года: напрямую секцию создать нельзя.
		// Переносим строки в отдельную таблицу и присоединяем её.
		log.Warn("в защитной секции есть события года: переносим в новую секцию",
			"year", year, "rows", inDefault)
		// Присоединение проверяет, что в защитной секции не осталось строк этого диапазона,
		// поэтому сначала переносим строки, потом присоединяем — всё в одной транзакции.
		if _, err := tx.Exec(ctx, fmt.Sprintf("CREATE TABLE %s (LIKE %s INCLUDING DEFAULTS INCLUDING CONSTRAINTS INCLUDING INDEXES)", name, tbl)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, fmt.Sprintf(`
			WITH moved AS (
				DELETE FROM %s WHERE created_at >= $1 AND created_at < $2 RETURNING *
			) INSERT INTO %s SELECT * FROM moved`, pgx.Identifier{DefaultTable}.Sanitize(), name), from, to)
		if err != nil {
			return err
		}
		moved = tag.RowsAffected()
		_, err = tx.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ATTACH PARTITION %s %s", tbl, name, boundSQL(year)))
		return err
	})
	return moved, err
}

func dropPartition(ctx context.Context, c Conn, partition string) error {
	name := pgx.Identifier{partition}.Sanitize()
	return db.InTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '10s'`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf("ALTER TABLE %s DETACH PARTITION %s", pgx.Identifier{Table}.Sanitize(), name)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DROP TABLE "+name)
		return err
	})
}
