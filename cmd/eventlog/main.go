// Команда eventlog обслуживает журнал событий попыток (FR-AC-13): создаёт секции на
// следующие годы заранее и удаляет секции старше срока хранения (настройка
// event_log_retention_years, по умолчанию 3 года). Запускается по cron или systemd timer,
// например раз в месяц; повторный запуск безопасен.
//
//	eventlog [--dry-run] [--ahead N]
//
// Подключение — DATABASE_URL (или DATABASE_URL_FILE) суперпользователя — владельца схемы,
// как у migrate: роль приложения не может создавать и удалять таблицы.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/config"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/eventlog"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
)

// defaultAhead — на сколько лет после текущего держать секции заранее.
const defaultAhead = 3

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "eventlog:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("eventlog", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "только показать, что будет создано и удалено, ничего не менять")
	ahead := fs.Int("ahead", defaultAhead, "на сколько лет после текущего создавать секции заранее")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("лишние аргументы: %v", fs.Args())
	}

	cfg, err := config.LoadMigrate(os.Getenv)
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	res, err := eventlog.Maintain(ctx, pool, log, eventlog.Options{DryRun: *dry, Ahead: *ahead})
	if err != nil {
		return err
	}
	log.Info("обслуживание журнала событий завершено",
		"dry_run", *dry, "created", res.Created, "dropped", res.Dropped, "moved_from_default", res.Moved)
	return nil
}
