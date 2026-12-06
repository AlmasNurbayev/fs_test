package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/config"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/service"
	"github.com/AlmasNurbayev/fs_test/migrations"
)

// createAdmin создаёт администратора — запасного, если доступ потерян, или первого, если он
// не задан через INITIAL_ADMIN_*. Пароль нужно сменить при первом входе (FR-AU-8).
//
//	api create-admin -login admin -name "Иванов Иван"                 пароль сгенерировать и вывести
//	echo 'пароль' | api create-admin -login admin -name "..." -password-stdin
//
// Пароль не передаётся аргументом: он остался бы в истории оболочки и в списке процессов.
func createAdmin(args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	login := fs.String("login", "", "логин (латиница, цифры, . _ @ -; от 3 до 64 знаков)")
	name := fs.String("name", "", "ФИО")
	fromStdin := fs.Bool("password-stdin", false, "прочитать пароль из первой строки stdin")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *login == "" || *name == "" {
		fs.Usage()
		return errors.New("нужны -login и -name")
	}

	var password *string
	if *fromStdin {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("чтение пароля: %w", err)
		}
		p := strings.TrimRight(line, "\r\n")
		password = &p
	}

	cfg, err := config.LoadAPI(os.Getenv)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	want, err := migrations.Latest()
	if err != nil {
		return err
	}
	if err := db.CheckSchema(ctx, pool, want); err != nil {
		return err
	}

	users := service.NewUsers(service.NewAuth(pool, service.NewSettings(pool, time.Now), time.Now))
	u, generated, err := users.CreateAdmin(ctx, *login, *name, password, true)
	if err != nil {
		return describe(err)
	}
	fmt.Printf("Администратор создан: id=%d, логин %s\n", u.ID, u.Login)
	if generated != "" {
		fmt.Printf("Пароль (показывается один раз): %s\n", generated)
	}
	fmt.Println("При первом входе пароль нужно сменить.")
	return nil
}

// describe делает ошибку API читаемой в терминале и в логе.
func describe(err error) error {
	if e := apierr.FromDB(err); e != nil {
		return fmt.Errorf("%s", e.Message)
	}
	if e, ok := apierr.As(err); ok {
		if fields := describeFields(e.Details); fields != "" {
			return fmt.Errorf("%s: %s", e.Message, fields)
		}
		return fmt.Errorf("%s", e.Message)
	}
	return err
}

// fieldProblems — коды ошибок полей (details.fields) по-русски для командной строки.
var fieldProblems = map[string]string{
	"required":  "не задано",
	"invalid":   "неверный формат",
	"too_short": "слишком короткое",
	"too_long":  "слишком длинное",
}

// describeFields — «password: слишком короткое (минимум 10 символов)» вместо map[...].
func describeFields(details any) string {
	d, ok := details.(map[string]any)
	if !ok {
		return ""
	}
	fields, ok := d["fields"].(map[string]string)
	if !ok || len(fields) == 0 {
		return ""
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		code := fields[name]
		text, known := fieldProblems[code]
		if !known {
			text = code
		}
		if minLen, ok := d["min_length"].(int); ok && code == "too_short" {
			text += fmt.Sprintf(" (минимум %d символов)", minLen)
		}
		parts = append(parts, name+": "+text)
	}
	return strings.Join(parts, "; ")
}

// bootstrapAdmin создаёт первого администратора из INITIAL_ADMIN_*, если в базе нет ни одного
// активного (FR-AU-8). Если администратор есть, переменные ничего не меняют. Ошибка создания
// (например, логин занят) останавливает запуск: иначе система поднимется без входа.
func bootstrapAdmin(ctx context.Context, log *slog.Logger, users *service.Users, a config.InitialAdmin) error {
	if !a.Enabled() {
		return nil
	}
	u, err := users.BootstrapAdmin(ctx, a.Login, a.FullName, a.Password)
	switch {
	case errors.Is(err, service.ErrAdminExists):
		log.Info("администратор уже есть, INITIAL_ADMIN_* не используются — их можно убрать из окружения")
		return nil
	case err != nil:
		return fmt.Errorf("первый администратор из INITIAL_ADMIN_*: %w", describe(err))
	}
	log.Warn("создан первый администратор из INITIAL_ADMIN_*; при входе он сменит пароль, переменные можно убрать",
		"user_id", u.ID, "login", u.Login)
	return nil
}
