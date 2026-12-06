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
