package auth

import "time"

// Policy — настройки входа и сессий из таблицы settings (FR-AU-1, FR-AU-2, FR-AU-4, FR-CL-7).
type Policy struct {
	SessionIdle             time.Duration // session_idle_minutes: срок без активности
	SessionMax              time.Duration // session_max_hours: абсолютный срок
	PasswordMinLength       int           // password_min_length
	GeneratedPasswordLength int           // generated_password_length
	LoginMaxFailures        int           // login_max_failures: после скольких неудач блокировка
	LoginLockMax            time.Duration // login_lock_minutes_max: предел блокировки
}

// DefaultPolicy — значения по умолчанию, совпадают с начальными настройками миграции.
func DefaultPolicy() Policy {
	return Policy{
		SessionIdle:             480 * time.Minute,
		SessionMax:              168 * time.Hour,
		PasswordMinLength:       10,
		GeneratedPasswordLength: 10,
		LoginMaxFailures:        5,
		LoginLockMax:            15 * time.Minute,
	}
}

// LastSeenStep — как часто обновляется last_seen_at сессии: не чаще раза в минуту,
// чтобы каждый запрос не превращался в запись в базу.
const LastSeenStep = time.Minute

// FailureWindow — неудачи старше этого срока не считаются «подряд»: счётчик начинается заново.
const FailureWindow = 24 * time.Hour

// SessionState — то, что нужно для проверки сессии.
type SessionState struct {
	LastSeenAt time.Time
	ExpiresAt  time.Time
	Revoked    bool
	UserActive bool
	// ResultOnly — сессия по ссылке, попытка которой завершена: нужна только чтобы смотреть
	// результат и живёт до своего срока без учёта бездействия (решение 119).
	ResultOnly bool
}

// SessionValid — сессия действует, если не отозвана, не истёк абсолютный срок и срок
// без активности (кроме сессии только для результата), а пользователь не заблокирован
// (FR-AU-2, FR-AU-7, решение 119).
func (p Policy) SessionValid(s SessionState, now time.Time) bool {
	return !s.Revoked && s.UserActive &&
		now.Before(s.ExpiresAt) &&
		(s.ResultOnly || now.Before(s.LastSeenAt.Add(p.SessionIdle)))
}

// NeedsTouch — пора ли обновить last_seen_at.
func NeedsTouch(lastSeen, now time.Time) bool {
	return now.Sub(lastSeen) >= LastSeenStep
}

// LockDuration — на сколько закрыть вход с пары «логин + IP» после failures неудач подряд
// (FR-AU-4): до порога — 0, на пороге — 1 минута, дальше каждая неудача удваивает срок,
// но не больше LoginLockMax.
func (p Policy) LockDuration(failures int) time.Duration {
	if p.LoginMaxFailures < 1 || failures < p.LoginMaxFailures {
		return 0
	}
	d := time.Minute
	for i := p.LoginMaxFailures; i < failures && d < p.LoginLockMax; i++ {
		d *= 2
	}
	return min(d, p.LoginLockMax)
}
