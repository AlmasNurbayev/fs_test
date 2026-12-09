// Package service — бизнес-логика (слой service): транзакции, проверки прав и правил,
// перевод в ошибки API. HTTP не знает, SQL — только через пакет repo.
package service

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// settingsTTL — как долго настройки берутся из памяти. Изменение в админке начинает
// действовать не позже чем через этот срок.
const settingsTTL = 30 * time.Second

// Settings — кеш таблицы settings.
type Settings struct {
	q   db.DBTX
	now func() time.Time

	mu       sync.Mutex
	loadedAt time.Time
	policy   auth.Policy
	images   ImageLimits
	reserve  float64
	timeZone string
	grace    time.Duration
}

// defaultDeadlineGrace — допуск на сетевую задержку после дедлайна попытки (FR-AC-3).
const defaultDeadlineGrace = 2 * time.Second

// DeadlineGrace — допуск после дедлайна из настроек.
func (s *Settings) DeadlineGrace(ctx context.Context) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		return defaultDeadlineGrace, err
	}
	return s.grace, nil
}

// defaultReserveRatio — запас вопросов, ниже которого предупреждают о повторах (FR-T-4).
const defaultReserveRatio = 1.5

// ReserveRatio — коэффициент запаса вопросов из настроек.
func (s *Settings) ReserveRatio(ctx context.Context) (float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		return defaultReserveRatio, err
	}
	return s.reserve, nil
}

// defaultTimeZone — пояс срока назначения, если он не задан в настройках (FR-AS-2).
const defaultTimeZone = "Asia/Almaty"

// TimeZone — часовой пояс по умолчанию для сроков назначения.
func (s *Settings) TimeZone(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		return defaultTimeZone, err
	}
	return s.timeZone, nil
}

// ImageLimits — пределы загружаемой картинки (FR-IMG-3).
type ImageLimits struct {
	MaxBytes int // размер файла
	MaxSide  int // ширина и высота в пикселях
}

// defaultImageLimits — если настройки не заданы.
var defaultImageLimits = ImageLimits{MaxBytes: 2 << 20, MaxSide: 2000}

// NewSettings создаёт кеш настроек.
func NewSettings(q db.DBTX, now func() time.Time) *Settings {
	return &Settings{q: q, now: now}
}

// Policy — политика входа и сессий. При ошибке чтения отдаёт последнее известное
// значение, а если его нет — значения по умолчанию.
func (s *Settings) Policy(ctx context.Context) (auth.Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		return auth.DefaultPolicy(), err
	}
	return s.policy, nil
}

// ImageLimits — пределы картинки из настроек.
func (s *Settings) ImageLimits(ctx context.Context) (ImageLimits, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(ctx); err != nil {
		return defaultImageLimits, err
	}
	return s.images, nil
}

// refresh перечитывает настройки, если кеш устарел; вызывается под s.mu. Ошибка — только
// когда прочитать нельзя и прежних значений нет.
func (s *Settings) refresh(ctx context.Context) error {
	if !s.loadedAt.IsZero() && s.now().Sub(s.loadedAt) < settingsTTL {
		return nil
	}
	raw, err := repo.LoadSettings(ctx, s.q)
	if err != nil {
		if s.loadedAt.IsZero() {
			return err
		}
		return nil
	}
	s.policy = policyFrom(raw)
	s.images = defaultImageLimits
	intSetting(raw, "image_max_bytes", func(v int) { s.images.MaxBytes = v })
	intSetting(raw, "image_max_side", func(v int) { s.images.MaxSide = v })
	s.reserve = defaultReserveRatio
	var ratio float64
	if err := json.Unmarshal(raw["test_pool_reserve_ratio"], &ratio); err == nil && ratio >= 1 {
		s.reserve = ratio
	}
	s.grace = defaultDeadlineGrace
	intSetting(raw, "deadline_grace_seconds", func(v int) { s.grace = time.Duration(v) * time.Second })
	s.timeZone = defaultTimeZone
	var zone string
	if err := json.Unmarshal(raw["default_time_zone"], &zone); err == nil {
		if _, ok := loadZone(zone); ok {
			s.timeZone = zone
		}
	}
	s.loadedAt = s.now()
	return nil
}

// Invalidate сбрасывает кеш (после изменения настроек).
func (s *Settings) Invalidate() {
	s.mu.Lock()
	s.loadedAt = time.Time{}
	s.mu.Unlock()
}

func policyFrom(raw map[string]json.RawMessage) auth.Policy {
	p := auth.DefaultPolicy()
	intSetting(raw, "session_idle_minutes", func(v int) { p.SessionIdle = time.Duration(v) * time.Minute })
	intSetting(raw, "session_max_hours", func(v int) { p.SessionMax = time.Duration(v) * time.Hour })
	intSetting(raw, "password_min_length", func(v int) { p.PasswordMinLength = v })
	intSetting(raw, "generated_password_length", func(v int) { p.GeneratedPasswordLength = v })
	intSetting(raw, "login_max_failures", func(v int) { p.LoginMaxFailures = v })
	intSetting(raw, "login_lock_minutes_max", func(v int) { p.LoginLockMax = time.Duration(v) * time.Minute })
	return p
}

// intSetting применяет целое положительное значение; неверное значение игнорируется
// (остаётся значение по умолчанию), чтобы опечатка в настройке не закрыла вход.
func intSetting(raw map[string]json.RawMessage, key string, apply func(int)) {
	v, ok := raw[key]
	if !ok {
		return
	}
	var n int
	if err := json.Unmarshal(v, &n); err != nil || n <= 0 {
		return
	}
	apply(n)
}
