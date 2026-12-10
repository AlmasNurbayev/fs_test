// Команда api — HTTP-сервер системы тестирования.
//
// Настройки — из переменных окружения (internal/config). Перед стартом сверяет
// версию схемы БД и не запускается при несовпадении (NFR-M-2).
//
//	api                запустить сервер
//	api healthcheck    проверить /healthz запущенного сервера (для healthcheck в Docker)
//	api create-admin   создать администратора (см. createAdmin)
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // база часовых поясов внутри бинарника: TZ и пояса назначений (FR-AS-2) работают в любом образе

	"github.com/AlmasNurbayev/fs_test/internal/config"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/eventlog"
	"github.com/AlmasNurbayev/fs_test/internal/httpapi"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
	"github.com/AlmasNurbayev/fs_test/internal/pdf"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
	"github.com/AlmasNurbayev/fs_test/migrations"
)

// finishInterval — как часто ищутся попытки, время которых вышло.
const finishInterval = 10 * time.Second

// version задаётся при сборке: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			os.Exit(healthcheck())
		case "create-admin":
			if err := createAdmin(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "create-admin:", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadAPI(os.Getenv)
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	// Пул закрывается последним: после остановки HTTP-сервера и фоновых задач. Close ждёт,
	// пока вернутся все занятые соединения.
	defer func() {
		log.Info("закрытие подключений к БД")
		pool.Close()
		log.Info("api остановлен")
	}()

	want, err := migrations.Latest()
	if err != nil {
		return err
	}
	if err := db.CheckSchema(ctx, pool, want); err != nil {
		return err
	}

	settings := service.NewSettings(pool, time.Now)
	authSvc := service.NewAuth(pool, settings, time.Now)
	users := service.NewUsers(authSvc)
	if err := bootstrapAdmin(ctx, log, users, cfg.InitialAdmin); err != nil {
		return err
	}
	// Секции журнала событий: нет нужной — /readyz сообщает, а в логе предупреждение при старте.
	readiness := func(ctx context.Context) ([]eventlog.Problem, error) {
		parts, err := eventlog.List(ctx, pool)
		if err != nil {
			return nil, err
		}
		return eventlog.Check(time.Now(), parts), nil
	}
	if problems, err := readiness(ctx); err != nil {
		return err
	} else {
		for _, p := range problems {
			log.Warn(p.Message, "code", p.Code)
		}
	}
	attempts := service.NewAttempts(authSvc, repo.PGBlobs{})
	images := service.NewImages(authSvc, repo.PGBlobs{})
	// PDF — Typst CLI (решение 62): без него выгрузки не работают, поэтому API не стартует.
	renderer, err := pdf.New(ctx, cfg.TempDir, pdf.DefaultParallel, pdf.DefaultTimeout)
	if err != nil {
		return err
	}
	log.Info("pdf: typst", "version", renderer.Version())
	docs := service.NewDocuments(authSvc, repo.PGBlobs{}, renderer)
	// Попытки с вышедшим временем закрываются и при закрытой вкладке (FR-AT-6). При остановке
	// цикл дожидается конца текущего прохода, пул закрывается после него.
	var background sync.WaitGroup
	background.Go(func() { attempts.Run(ctx, log, finishInterval) })
	defer background.Wait()
	handler := httpapi.NewRouter(httpapi.Deps{
		Logger: log, DB: pool, Version: version, Readiness: readiness,
		Auth: authSvc, Users: users, Clients: service.NewClients(authSvc), Reports: service.NewReports(authSvc, docs), Examinees: service.NewExaminees(authSvc),
		Projects: service.NewProjects(authSvc), Software: service.NewSoftware(authSvc), Topics: service.NewTopics(authSvc), Questions: service.NewQuestions(authSvc), Images: images, Imports: service.NewImports(authSvc, images, cfg.TempDir, log), Tests: service.NewTests(authSvc),
		Assignments: service.NewAssignments(authSvc, cfg.PublicURL),
		Attempts:    attempts,
		Organizer:   service.NewOrganizer(authSvc, repo.PGBlobs{}, docs),
		PublicURL:   cfg.PublicURL, CookieSecure: cfg.CookieSecure, TrustedProxies: cfg.TrustedProxies,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute, // загрузка ZIP до 200 МБ (FR-IMP-8)
		WriteTimeout:      5 * time.Minute, // выгрузка отчётов
		IdleTimeout:       2 * time.Minute,
		// Не ctx: по сигналу запросы в работе не прерываются, Shutdown даёт им закончить.
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("api запущен", "addr", cfg.HTTPAddr, "version", version, "schema", want)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		stop() // фоновые задачи тоже останавливаются
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("остановка api")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("остановка сервера: %w", err)
		}
		log.Info("http-сервер остановлен")
	}
	return nil
}

// healthcheck обращается к /healthz на локальном адресе. В образе нет curl, поэтому так.
func healthcheck() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := http.Client{Timeout: 3 * time.Second}
	// Адрес — собственный HTTP_ADDR процесса, а не ввод пользователя.
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz") //nolint:gosec,noctx // G704: локальный адрес из конфигурации
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: статус", resp.StatusCode)
		return 1
	}
	return 0
}
