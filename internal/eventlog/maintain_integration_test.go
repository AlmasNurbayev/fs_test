//go:build integration

package eventlog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Обслуживание секций на настоящем PostgreSQL (FR-AC-12, FR-AC-13): отдельная база с журналом
// той же формы, что в первой миграции, — чтобы удаление секций не задело базу остальных тестов.
// Нужен суперпользователь: TEST_ADMIN_DATABASE_URL (его задаёт scripts/test-integration.sh).
func newLogDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := os.Getenv("TEST_ADMIN_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_ADMIN_DATABASE_URL не задан: запуск через task test-integration")
	}
	ctx := context.Background()
	admin, err := db.Open(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "evlog_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(adminURL)
	u.Path = "/" + name
	pool, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	for _, q := range []string{
		`CREATE TABLE settings (key text PRIMARY KEY, value jsonb NOT NULL)`,
		`INSERT INTO settings VALUES ('event_log_retention_years', '3')`,
		`CREATE TABLE attempt_events (
			id bigserial NOT NULL, attempt_id bigint NOT NULL, type text NOT NULL,
			payload jsonb NOT NULL DEFAULT '{}', created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (id, created_at)) PARTITION BY RANGE (created_at)`,
		`CREATE TABLE attempt_events_2026 PARTITION OF attempt_events FOR VALUES FROM ('2026-01-01 00:00:00+00') TO ('2027-01-01 00:00:00+00')`,
		`CREATE TABLE attempt_events_2027 PARTITION OF attempt_events FOR VALUES FROM ('2027-01-01 00:00:00+00') TO ('2028-01-01 00:00:00+00')`,
		`CREATE TABLE attempt_events_2028 PARTITION OF attempt_events FOR VALUES FROM ('2028-01-01 00:00:00+00') TO ('2029-01-01 00:00:00+00')`,
		`CREATE TABLE attempt_events_2029 PARTITION OF attempt_events FOR VALUES FROM ('2029-01-01 00:00:00+00') TO ('2030-01-01 00:00:00+00')`,
		`CREATE TABLE attempt_events_default PARTITION OF attempt_events DEFAULT`,
		`CREATE INDEX attempt_events_attempt_idx ON attempt_events (attempt_id, created_at)`,
		`INSERT INTO attempt_events (attempt_id, type, created_at) VALUES
			(1, 'start', '2026-03-01 10:00:00+00'), (1, 'finish', '2029-03-01 10:00:00+00'),
			(2, 'start', '2031-05-01 10:00:00+00'), (2, 'finish', '2031-05-02 10:00:00+00')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return pool
}

func partitionNames(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	parts, err := List(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range parts {
		out = append(out, p.Name)
	}
	slices.Sort(out)
	return out
}

func TestMaintain(t *testing.T) {
	ctx := context.Background()
	pool := newLogDB(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return time.Date(2030, 1, 5, 0, 0, 0, 0, time.UTC) }
	before := partitionNames(t, pool)

	// Пробный запуск ничего не меняет, но показывает план.
	res, err := Maintain(ctx, pool, log, Options{DryRun: true, Ahead: 3, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Created, []int{2030, 2031, 2032, 2033}) || !slices.Equal(res.Dropped, []string{"attempt_events_2026"}) {
		t.Fatalf("план dry-run: %+v", res)
	}
	if got := partitionNames(t, pool); !slices.Equal(got, before) {
		t.Fatalf("dry-run изменил секции: %v", got)
	}

	// Боевой запуск: 2031-й уже принял события через защитную секцию — их переносят.
	if res, err = Maintain(ctx, pool, log, Options{Ahead: 3, Now: now}); err != nil {
		t.Fatal(err)
	}
	if res.Moved != 2 {
		t.Fatalf("перенесено строк: %d, ждали 2", res.Moved)
	}
	want := []string{"attempt_events_2027", "attempt_events_2028", "attempt_events_2029", "attempt_events_2030",
		"attempt_events_2031", "attempt_events_2032", "attempt_events_2033"}
	if got := partitionNames(t, pool); !slices.Equal(got, want) {
		t.Fatalf("секции: %v", got)
	}
	var inDefault, total int
	var inYear2031 int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM attempt_events_default),
		(SELECT count(*) FROM attempt_events), (SELECT count(*) FROM attempt_events_2031)`).Scan(&inDefault, &total, &inYear2031); err != nil {
		t.Fatal(err)
	}
	// Секция 2026 удалена вместе со своим событием; остальные на месте, защитная пуста.
	if inDefault != 0 || total != 3 || inYear2031 != 2 {
		t.Fatalf("default=%d всего=%d в 2031=%d", inDefault, total, inYear2031)
	}

	// Запись через общую таблицу продолжает работать и попадает в нужную секцию.
	var table string
	if err := pool.QueryRow(ctx, `INSERT INTO attempt_events (attempt_id, type, created_at)
		VALUES (3, 'start', '2032-02-02 00:00:00+00') RETURNING tableoid::regclass::text`).Scan(&table); err != nil {
		t.Fatal(err)
	}
	if table != "attempt_events_2032" {
		t.Fatalf("событие 2032 года в %s", table)
	}

	// Повторный запуск — ничего.
	if res, err = Maintain(ctx, pool, log, Options{Ahead: 3, Now: now}); err != nil || len(res.Created)+len(res.Dropped) != 0 {
		t.Fatalf("повторный запуск: %+v %v", res, err)
	}
	// Эта же база для /readyz: секции на 2030 есть, до конца года далеко.
	parts, err := List(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if p := Check(now(), parts); len(p) != 0 {
		t.Fatalf("замечания после обслуживания: %+v", p)
	}
}

func TestMaintainRetentionSetting(t *testing.T) {
	ctx := context.Background()
	pool := newLogDB(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := pool.Exec(ctx, `UPDATE settings SET value = '0' WHERE key = 'event_log_retention_years'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Maintain(ctx, pool, log, Options{Ahead: 1}); err == nil {
		t.Fatal("срок хранения 0 должен быть ошибкой, а не удалением всего журнала")
	}
	if got := partitionNames(t, pool); len(got) != 4 {
		t.Fatalf("при ошибке настройки секции тронуты: %v", got)
	}
}
