package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) Getenv {
	return func(k string) string { return m[k] }
}

func TestLoadAPIDefaults(t *testing.T) {
	cfg, err := LoadAPI(env(map[string]string{
		"DATABASE_URL": "postgres://ts_app:x@db/fs_test",
		"PUBLIC_URL":   "https://tests.example.com/",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || !cfg.CookieSecure || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("значения по умолчанию: %+v", cfg)
	}
	if got := cfg.PublicURL.String(); got != "https://tests.example.com" {
		t.Errorf("PublicURL = %q", got)
	}
	if want := filepath.Join(os.TempDir(), "fs_test"); cfg.TempDir != want {
		t.Errorf("TempDir = %q, ожидалось %q", cfg.TempDir, want)
	}
}

func TestTempDir(t *testing.T) {
	cfg, err := LoadAPI(env(map[string]string{
		"DATABASE_URL": "postgres://ts_app:x@db/fs_test",
		"PUBLIC_URL":   "https://tests.example.com/",
		"TEMP_DIR":     "/var/lib/fs_test",
	}))
	if err != nil || cfg.TempDir != "/var/lib/fs_test" {
		t.Errorf("TempDir = %q, %v", cfg.TempDir, err)
	}
}

func TestLoadAPICollectsAllErrors(t *testing.T) {
	_, err := LoadAPI(env(map[string]string{
		"PUBLIC_URL":      "tests.example.com",
		"COOKIE_SECURE":   "может быть",
		"LOG_LEVEL":       "громко",
		"TRUSTED_PROXIES": "10.0.0.0/8, не-сеть",
	}))
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	for _, name := range []string{"DATABASE_URL", "PUBLIC_URL", "COOKIE_SECURE", "LOG_LEVEL", "TRUSTED_PROXIES"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("в ошибке нет %s: %v", name, err)
		}
	}
}

func TestSecretFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	if err := os.WriteFile(path, []byte("postgres://from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadMigrate(env(map[string]string{"DATABASE_URL_FILE": path}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres://from-file" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}

	_, err = LoadMigrate(env(map[string]string{"DATABASE_URL": "a", "DATABASE_URL_FILE": path}))
	if err == nil {
		t.Error("ожидалась ошибка при одновременном DATABASE_URL и DATABASE_URL_FILE")
	}
}

func TestTrustedProxies(t *testing.T) {
	cfg, err := LoadAPI(env(map[string]string{
		"DATABASE_URL":    "x",
		"PUBLIC_URL":      "http://localhost:8080",
		"TRUSTED_PROXIES": "172.16.5.1/12, 127.0.0.1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"172.16.0.0/12", "127.0.0.1/32"}
	if len(cfg.TrustedProxies) != len(want) {
		t.Fatalf("TrustedProxies = %v", cfg.TrustedProxies)
	}
	for i, p := range cfg.TrustedProxies {
		if p.String() != want[i] {
			t.Errorf("TrustedProxies[%d] = %s, ожидалось %s", i, p, want[i])
		}
	}
}

func TestInitialAdmin(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "PUBLIC_URL": "https://t.example.kz"}
	load := func(extra map[string]string) (API, error) {
		env := map[string]string{}
		for k, v := range base {
			env[k] = v
		}
		for k, v := range extra {
			env[k] = v
		}
		return LoadAPI(func(k string) string { return env[k] })
	}

	cfg, err := load(nil)
	if err != nil || cfg.InitialAdmin.Enabled() {
		t.Fatalf("без переменных: %v %+v", err, cfg.InitialAdmin)
	}
	cfg, err = load(map[string]string{"INITIAL_ADMIN_LOGIN": "admin", "INITIAL_ADMIN_PASSWORD": "start-password"})
	if err != nil || !cfg.InitialAdmin.Enabled() || cfg.InitialAdmin.FullName != "Администратор" || cfg.InitialAdmin.Password != "start-password" {
		t.Fatalf("логин и пароль: %v %+v", err, cfg.InitialAdmin)
	}
	file := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(file, []byte("from-file-pw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = load(map[string]string{"INITIAL_ADMIN_LOGIN": "admin", "INITIAL_ADMIN_PASSWORD_FILE": file, "INITIAL_ADMIN_NAME": "Иванов Иван"})
	if err != nil || cfg.InitialAdmin.Password != "from-file-pw" || cfg.InitialAdmin.FullName != "Иванов Иван" {
		t.Fatalf("пароль из файла: %v %+v", err, cfg.InitialAdmin)
	}
	if _, err := load(map[string]string{"INITIAL_ADMIN_LOGIN": "admin"}); err == nil {
		t.Fatal("логин без пароля должен быть ошибкой")
	}
	if _, err := load(map[string]string{"INITIAL_ADMIN_PASSWORD": "x"}); err == nil {
		t.Fatal("пароль без логина должен быть ошибкой")
	}
}
