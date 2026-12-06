// Package config читает настройки развёртывания из переменных окружения (12-factor).
//
// В окружении — только то, что зависит от места установки, и секреты. Бизнес-настройки
// (сроки, лимиты, политика паролей) хранятся в таблице settings и меняются в админке.
//
// Для секретов поддерживается вариант с суффиксом _FILE: значение читается из файла
// (Docker secrets, NFR-S-10).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// API — настройки бинарника api.
type API struct {
	HTTPAddr       string         // HTTP_ADDR, по умолчанию :8080
	DatabaseURL    string         // DATABASE_URL (секрет), роль ts_app
	PublicURL      *url.URL       // PUBLIC_URL: адрес системы для ссылок и проверки Origin (NFR-S-5)
	CookieSecure   bool           // COOKIE_SECURE, по умолчанию true; false — только для локальной разработки по http
	TrustedProxies []netip.Prefix // TRUSTED_PROXIES: сети прокси, которым доверяем X-Forwarded-For
	LogLevel       slog.Level     // LOG_LEVEL: debug | info | warn | error, по умолчанию info
}

// Migrate — настройки бинарника migrate.
type Migrate struct {
	DatabaseURL string     // DATABASE_URL (секрет), роль ts_owner
	LogLevel    slog.Level // LOG_LEVEL
}

// Getenv — источник переменных; в тестах подменяется.
type Getenv func(string) string

// LoadAPI читает настройки api. Возвращает все ошибки сразу, а не первую.
func LoadAPI(getenv Getenv) (API, error) {
	r := reader{getenv: getenv}
	cfg := API{
		HTTPAddr:     r.str("HTTP_ADDR", ":8080"),
		DatabaseURL:  r.secret("DATABASE_URL"),
		PublicURL:    r.url("PUBLIC_URL"),
		CookieSecure: r.boolean("COOKIE_SECURE", true),
		LogLevel:     r.level("LOG_LEVEL"),
	}
	cfg.TrustedProxies = r.prefixes("TRUSTED_PROXIES")
	return cfg, errors.Join(r.errs...)
}

// LoadMigrate читает настройки migrate.
func LoadMigrate(getenv Getenv) (Migrate, error) {
	r := reader{getenv: getenv}
	cfg := Migrate{
		DatabaseURL: r.secret("DATABASE_URL"),
		LogLevel:    r.level("LOG_LEVEL"),
	}
	return cfg, errors.Join(r.errs...)
}

type reader struct {
	getenv Getenv
	errs   []error
}

func (r *reader) fail(name, format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, args...)))
}

func (r *reader) str(name, def string) string {
	if v := strings.TrimSpace(r.getenv(name)); v != "" {
		return v
	}
	return def
}

// secret читает обязательное значение из NAME или из файла NAME_FILE.
func (r *reader) secret(name string) string {
	v, file := r.getenv(name), r.getenv(name+"_FILE")
	switch {
	case v != "" && file != "":
		r.fail(name, "задано и %s, и %s_FILE — оставьте одно", name, name)
		return ""
	case file != "":
		b, err := os.ReadFile(file) //nolint:gosec // G304: путь к секрету задаёт администратор развёртывания
		if err != nil {
			r.fail(name, "не удалось прочитать %s_FILE: %v", name, err)
			return ""
		}
		v = string(b)
	}
	v = strings.TrimSpace(v)
	if v == "" {
		r.fail(name, "обязательная переменная не задана")
	}
	return v
}

func (r *reader) url(name string) *url.URL {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		r.fail(name, "обязательная переменная не задана")
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		r.fail(name, "ожидается адрес вида https://tests.example.com, получено %q", v)
		return nil
	}
	if u.Path != "" && u.Path != "/" {
		r.fail(name, "адрес без пути, получено %q", v)
		return nil
	}
	u.Path = ""
	return u
}

func (r *reader) boolean(name string, def bool) bool {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.fail(name, "ожидается true или false, получено %q", v)
		return def
	}
	return b
}

func (r *reader) level(name string) slog.Level {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return slog.LevelInfo
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		r.fail(name, "ожидается debug, info, warn или error, получено %q", v)
		return slog.LevelInfo
	}
	return l
}

// prefixes читает список сетей через запятую: 10.0.0.0/8, 172.16.0.0/12. Одиночный адрес — сеть /32 или /128.
func (r *reader) prefixes(name string) []netip.Prefix {
	var out []netip.Prefix
	for part := range strings.SplitSeq(r.getenv(name), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			addr, err := netip.ParseAddr(part)
			if err != nil {
				r.fail(name, "неверный адрес %q", part)
				continue
			}
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			r.fail(name, "неверная сеть %q", part)
			continue
		}
		out = append(out, p.Masked())
	}
	return out
}
