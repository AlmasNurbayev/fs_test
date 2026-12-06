package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/config"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/service"
	"github.com/AlmasNurbayev/fs_test/migrations"
)

// createAdmin создаёт администратора — первого или запасного, если доступ потерян.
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
	u, generated, err := users.CreateAdmin(ctx, *login, *name, password)
	if err != nil {
		if e := apierr.FromDB(err); e != nil {
			return fmt.Errorf("%s", e.Message)
		}
		if e, ok := apierr.As(err); ok {
			return fmt.Errorf("%s %v", e.Message, e.Details)
		}
		return err
	}
	fmt.Printf("Администратор создан: id=%d, логин %s\n", u.ID, u.Login)
	if generated != "" {
		fmt.Printf("Пароль (показывается один раз): %s\n", generated)
	}
	return nil
}
