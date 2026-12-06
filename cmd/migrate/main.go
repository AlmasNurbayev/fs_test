// Команда migrate применяет и откатывает миграции схемы БД (NFR-M-2).
//
// SQL-файлы встроены в бинарник. Подключение — DATABASE_URL (суперпользователь — владелец базы).
//
//	migrate up          применить все новые миграции
//	migrate down N      откатить N последних миграций (N обязателен)
//	migrate goto V      перейти к версии V
//	migrate version     показать текущую версию
//	migrate force V     пометить версию V как применённую и снять dirty (после ручного разбора)
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // база часовых поясов внутри бинарника: TZ и пояса назначений (FR-AS-2) работают в любом образе

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // драйвер pgx5://
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/AlmasNurbayev/fs_test/internal/config"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
	"github.com/AlmasNurbayev/fs_test/migrations"
)

const usage = `Использование: migrate <команда>

  up          применить все новые миграции
  down N      откатить N последних миграций
  goto V      перейти к версии V
  version     показать текущую версию
  force V     пометить версию V применённой и снять dirty

Подключение — переменная DATABASE_URL (или DATABASE_URL_FILE), суперпользователь — владелец базы.`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage)
		return nil
	}
	cmd, rest := args[0], args[1:]

	cfg, err := config.LoadMigrate(os.Getenv)
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel)

	m, err := open(cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer m.Close()

	switch cmd {
	case "up":
		if err := noArgs(cmd, rest); err != nil {
			return err
		}
		err = m.Up()
	case "down":
		n, perr := oneNumber(cmd, rest)
		if perr != nil {
			return perr
		}
		if n <= 0 {
			return errors.New("down: N должно быть больше нуля")
		}
		err = m.Steps(-n)
	case "goto":
		v, perr := oneNumber(cmd, rest)
		if perr != nil {
			return perr
		}
		if v <= 0 {
			return errors.New("goto: версия должна быть больше нуля")
		}
		err = m.Migrate(uint(v))
	case "force":
		v, perr := oneNumber(cmd, rest)
		if perr != nil {
			return perr
		}
		err = m.Force(v)
	case "version":
		if err := noArgs(cmd, rest); err != nil {
			return err
		}
	default:
		return fmt.Errorf("неизвестная команда %q\n\n%s", cmd, usage)
	}

	if errors.Is(err, migrate.ErrNoChange) {
		log.Info("изменений нет")
		err = nil
	}
	if err != nil {
		return err
	}
	return printVersion(m, log)
}

func open(databaseURL string, log *slog.Logger) (*migrate.Migrate, error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, err
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, toPgx5URL(databaseURL))
	if err != nil {
		return nil, fmt.Errorf("подключение к БД: %w", err)
	}
	m.Log = migrateLogger{log}
	m.LockTimeout = time.Minute
	return m, nil
}

// toPgx5URL меняет схему postgres:// на pgx5:// — так golang-migrate выбирает драйвер pgx v5.
func toPgx5URL(u string) string {
	for _, prefix := range []string{"postgres://", "postgresql://"} {
		if rest, ok := strings.CutPrefix(u, prefix); ok {
			return "pgx5://" + rest
		}
	}
	return u
}

func printVersion(m *migrate.Migrate, log *slog.Logger) error {
	v, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		log.Info("миграции не применялись")
		return nil
	}
	if err != nil {
		return err
	}
	log.Info("версия схемы", "version", v, "dirty", dirty)
	if dirty {
		return fmt.Errorf("миграция %d прервалась (dirty): разберите вручную и выполните force", v)
	}
	return nil
}

func noArgs(cmd string, rest []string) error {
	if len(rest) != 0 {
		return fmt.Errorf("%s: лишние аргументы %v", cmd, rest)
	}
	return nil
}

func oneNumber(cmd string, rest []string) (int, error) {
	if len(rest) != 1 {
		return 0, fmt.Errorf("%s: нужен один числовой аргумент", cmd)
	}
	n, err := strconv.Atoi(rest[0])
	if err != nil {
		return 0, fmt.Errorf("%s: %q — не число", cmd, rest[0])
	}
	return n, nil
}

type migrateLogger struct{ log *slog.Logger }

func (l migrateLogger) Printf(format string, v ...any) {
	l.log.Info(strings.TrimSpace(fmt.Sprintf(format, v...)))
}

func (l migrateLogger) Verbose() bool { return false }
