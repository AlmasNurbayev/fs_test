package service

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"runtime"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Auth — вход, сессии и профиль (FR-AU-1, FR-AU-2, FR-AU-4, FR-AU-7, FR-LANG-6).
type Auth struct {
	pool     *pgxpool.Pool
	settings *Settings
	now      func() time.Time
	// hashSlots ограничивает число одновременных argon2: каждое хеширование берёт
	// 19 МиБ памяти, и поток запросов входа не должен исчерпать память сервера.
	hashSlots chan struct{}
}

// NewAuth создаёт сервис входа.
func NewAuth(pool *pgxpool.Pool, settings *Settings, now func() time.Time) *Auth {
	return &Auth{
		pool:      pool,
		settings:  settings,
		now:       now,
		hashSlots: make(chan struct{}, max(2, runtime.NumCPU())),
	}
}

// withHashSlot выполняет fn, когда освободится слот хеширования.
func (s *Auth) withHashSlot(ctx context.Context, fn func()) error {
	select {
	case s.hashSlots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s.hashSlots }()
	fn()
	return nil
}

func (s *Auth) verify(ctx context.Context, hash *string, password string) (bool, error) {
	var (
		ok  bool
		err error
	)
	slotErr := s.withHashSlot(ctx, func() {
		if hash == nil {
			auth.BurnPasswordCheck(password)
			return
		}
		ok, err = auth.VerifyPassword(*hash, password)
	})
	if slotErr != nil {
		return false, slotErr
	}
	return ok, err
}

func (s *Auth) hash(ctx context.Context, password string) (string, error) {
	var (
		h   string
		err error
	)
	if slotErr := s.withHashSlot(ctx, func() { h, err = auth.HashPassword(password) }); slotErr != nil {
		return "", slotErr
	}
	return h, err
}

// LoginInput — данные входа.
type LoginInput struct {
	Login     string
	Password  string
	IP        netip.Addr
	UserAgent string
}

// LoginResult — выданная сессия.
type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	Principal *auth.Principal
}

// Login проверяет логин и пароль и открывает сессию.
func (s *Auth) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	policy, err := s.settings.Policy(ctx)
	if err != nil {
		return LoginResult{}, err
	}
	now := s.now()
	// Ключ задержки — логин в нижнем регистре: «Admin» и «admin» — одна пара (FR-AU-4).
	key := truncate(strings.ToLower(strings.TrimSpace(in.Login)), 254)

	until, err := repo.LoginLockedUntil(ctx, s.pool, key, in.IP)
	if err != nil {
		return LoginResult{}, err
	}
	if until != nil && now.Before(*until) {
		return LoginResult{}, apierr.ErrLoginLocked.WithRetryAfter(int(math.Ceil(until.Sub(now).Seconds())))
	}

	cand, err := repo.FindForLogin(ctx, s.pool, key)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return LoginResult{}, err
	}
	var hash *string
	if err == nil && cand.IsActive {
		hash = cand.PasswordHash
	}
	ok, err := s.verify(ctx, hash, in.Password)
	if err != nil && hash != nil {
		// испорченный хеш в базе — для пользователя это просто неверный пароль
		ok = false
	} else if err != nil {
		return LoginResult{}, err
	}
	if !ok {
		return LoginResult{}, s.registerFailure(ctx, policy, key, in.IP, now)
	}

	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return LoginResult{}, err
	}
	res := LoginResult{Token: token, ExpiresAt: now.Add(policy.SessionMax)}
	ip := in.IP
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repo.ClearLoginFailures(ctx, tx, key, in.IP); err != nil {
			return err
		}
		sid, err := repo.CreateSession(ctx, tx, repo.NewSession{
			UserID: cand.ID, TokenHash: tokenHash, Now: now, ExpiresAt: res.ExpiresAt,
			IP: &ip, UserAgent: truncate(in.UserAgent, 512),
		})
		if err != nil {
			return err
		}
		if err := repo.MarkLogin(ctx, tx, cand.ID, now); err != nil {
			return err
		}
		sp, err := repo.FindSession(ctx, tx, tokenHash)
		if err != nil {
			return err
		}
		sp.Principal.SessionID = sid
		res.Principal = &sp.Principal
		return nil
	})
	return res, err
}

// LinkInput — вход по одноразовой ссылке.
type LinkInput struct {
	Token     string
	IP        netip.Addr
	UserAgent string
}

// LoginByLink открывает сессию по токену ссылки (FR-AS-4). Она видит только своё
// назначение и живёт не дольше его срока (FR-AU-2). Ссылка при входе не расходуется.
func (s *Auth) LoginByLink(ctx context.Context, in LinkInput) (LoginResult, error) {
	if !auth.ValidTokenFormat(in.Token) {
		return LoginResult{}, apierr.ErrLinkInvalid
	}
	policy, err := s.settings.Policy(ctx)
	if err != nil {
		return LoginResult{}, err
	}
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return LoginResult{}, err
	}
	now := s.now()
	res := LoginResult{Token: token}
	ip := in.IP
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		link, err := repo.FindAccessLink(ctx, tx, auth.HashToken(in.Token))
		if errors.Is(err, repo.ErrNotFound) {
			return apierr.ErrLinkInvalid
		}
		if err != nil {
			return err
		}
		if err := linkError(link, now); err != nil {
			return err
		}
		// До старта сессия живёт не дольше срока назначения, во время попытки — до её
		// дедлайна и ещё немного, чтобы увидеть результат (FR-AU-2, решение 96). Cookie
		// живёт дольше: срок сервера сдвигается со стартом и продлением.
		res.ExpiresAt = now.Add(policy.SessionMax)
		until := link.EndsAt
		if link.Deadline != nil {
			until = link.Deadline.Add(linkResultWindow)
		}
		if res.ExpiresAt.Before(until) {
			until = res.ExpiresAt
		}
		sid, err := repo.CreateSession(ctx, tx, repo.NewSession{
			UserID: link.UserID, TokenHash: tokenHash, Now: now, ExpiresAt: until,
			IP: &ip, UserAgent: truncate(in.UserAgent, 512), LinkID: &link.LinkID,
		})
		if err != nil {
			return err
		}
		if err := repo.MarkLogin(ctx, tx, link.UserID, now); err != nil {
			return err
		}
		sp, err := repo.FindSession(ctx, tx, tokenHash)
		if err != nil {
			return err
		}
		sp.Principal.SessionID = sid
		res.Principal = &sp.Principal
		return nil
	})
	return res, err
}

func (s *Auth) registerFailure(ctx context.Context, policy auth.Policy, key string, ip netip.Addr, now time.Time) error {
	n, err := repo.RegisterLoginFailure(ctx, s.pool, key, ip, now, auth.FailureWindow)
	if err != nil {
		return err
	}
	if d := policy.LockDuration(n); d > 0 {
		if err := repo.LockLogin(ctx, s.pool, key, ip, now.Add(d)); err != nil {
			return err
		}
	}
	return apierr.ErrInvalidCredentials
}

// Authenticate проверяет токен из cookie и возвращает пользователя запроса.
// nil без ошибки — сессии нет или она недействительна.
func (s *Auth) Authenticate(ctx context.Context, token string) (*auth.Principal, error) {
	if !auth.ValidTokenFormat(token) {
		return nil, nil
	}
	policy, err := s.settings.Policy(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := repo.FindSession(ctx, s.pool, auth.HashToken(token))
	if errors.Is(err, repo.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	if !policy.SessionValid(sp.State, now) {
		return nil, nil
	}
	if auth.NeedsTouch(sp.State.LastSeenAt, now) {
		if err := repo.TouchSession(ctx, s.pool, sp.Principal.SessionID, now); err != nil {
			return nil, err
		}
	}
	return &sp.Principal, nil
}

// Logout отзывает текущую сессию.
func (s *Auth) Logout(ctx context.Context, p *auth.Principal) error {
	err := repo.RevokeSession(ctx, s.pool, p.UserID, p.SessionID,
		repo.Revocation{By: &p.UserID, Reason: repo.RevokeLogout, Now: s.now()})
	if errors.Is(err, repo.ErrNotFound) {
		return nil
	}
	return err
}

// ListSessions — действующие сессии пользователя.
func (s *Auth) ListSessions(ctx context.Context, userID int64) ([]repo.Session, error) {
	policy, err := s.settings.Policy(ctx)
	if err != nil {
		return nil, err
	}
	return repo.ListActiveSessions(ctx, s.pool, userID, s.now(), policy.SessionIdle)
}

// RevokeOwnSession — пользователь отзывает свою сессию, кроме текущей (FR-AU-7).
func (s *Auth) RevokeOwnSession(ctx context.Context, p *auth.Principal, sessionID int64) error {
	if sessionID == p.SessionID {
		return apierr.ErrSessionIsCurrent
	}
	return notFound(repo.RevokeSession(ctx, s.pool, p.UserID, sessionID,
		repo.Revocation{By: &p.UserID, Reason: repo.RevokeUser, Now: s.now()}))
}

// RevokeOtherSessions — все свои сессии, кроме текущей.
func (s *Auth) RevokeOtherSessions(ctx context.Context, p *auth.Principal) (int64, error) {
	return repo.RevokeUserSessions(ctx, s.pool, p.UserID, p.SessionID,
		repo.Revocation{By: &p.UserID, Reason: repo.RevokeUser, Now: s.now()})
}

// ChangePassword — смена своего пароля; остальные сессии отзываются (FR-AU-7).
func (s *Auth) ChangePassword(ctx context.Context, p *auth.Principal, current, next string) error {
	policy, err := s.settings.Policy(ctx)
	if err != nil {
		return err
	}
	if err := passwordPolicyError("new_password", next, policy); err != nil {
		return err
	}
	hash, err := repo.GetPasswordHash(ctx, s.pool, p.UserID)
	if err != nil {
		return err
	}
	ok, err := s.verify(ctx, hash, current)
	if err != nil || !ok || hash == nil {
		return apierr.ErrWrongPassword
	}
	newHash, err := s.hash(ctx, next)
	if err != nil {
		return err
	}
	now := s.now()
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repo.SetPasswordHash(ctx, tx, p.UserID, newHash, false, now); err != nil {
			return err
		}
		_, err := repo.RevokeUserSessions(ctx, tx, p.UserID, p.SessionID,
			repo.Revocation{By: &p.UserID, Reason: repo.RevokePasswordChange, Now: now})
		return err
	})
}

// SetPreferredLang сохраняет язык тестируемого (FR-LANG-6, FR-LANG-8).
func (s *Auth) SetPreferredLang(ctx context.Context, p *auth.Principal, lang string) error {
	if lang != "ru" && lang != "kk" {
		return apierr.FieldErrors(map[string]string{"lang": "invalid"})
	}
	return repo.SetPreferredLang(ctx, s.pool, p.UserID, lang, s.now())
}

// canManageSessions — администратор управляет сессиями любого пользователя, менеджер —
// тестируемых своих клиентов (FR-AU-7, FR-ROLE-2). Чужой пользователь выглядит как
// несуществующий, чтобы не раскрывать ID (NFR-S-2).
func (s *Auth) canManageSessions(ctx context.Context, p *auth.Principal, userID int64) error {
	if p.Can(auth.PermSessionsAny) {
		ok, err := repo.UserExists(ctx, s.pool, userID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.ErrNotFound
		}
		return nil
	}
	if p.Can(auth.PermSessionsExaminees) {
		clientID, err := repo.ExamineeClientID(ctx, s.pool, userID)
		if errors.Is(err, repo.ErrNotFound) || (err == nil && !p.CanSeeClient(clientID)) {
			return apierr.ErrNotFound
		}
		return err
	}
	return apierr.ErrForbidden
}

func revokerReason(p *auth.Principal) string {
	if p.Can(auth.PermSessionsAny) {
		return repo.RevokeAdmin
	}
	return repo.RevokeManager
}

// ListUserSessions — сессии другого пользователя.
func (s *Auth) ListUserSessions(ctx context.Context, p *auth.Principal, userID int64) ([]repo.Session, error) {
	if err := s.canManageSessions(ctx, p, userID); err != nil {
		return nil, err
	}
	return s.ListSessions(ctx, userID)
}

// RevokeUserSession отзывает сессию другого пользователя.
func (s *Auth) RevokeUserSession(ctx context.Context, p *auth.Principal, userID, sessionID int64) error {
	if err := s.canManageSessions(ctx, p, userID); err != nil {
		return err
	}
	return notFound(repo.RevokeSession(ctx, s.pool, userID, sessionID,
		repo.Revocation{By: &p.UserID, Reason: revokerReason(p), Now: s.now()}))
}

// RevokeAllUserSessions отзывает все сессии другого пользователя (кроме текущей сессии
// самого администратора, если он отзывает свои).
func (s *Auth) RevokeAllUserSessions(ctx context.Context, p *auth.Principal, userID int64) (int64, error) {
	if err := s.canManageSessions(ctx, p, userID); err != nil {
		return 0, err
	}
	except := int64(0)
	if userID == p.UserID {
		except = p.SessionID
	}
	return repo.RevokeUserSessions(ctx, s.pool, userID, except,
		repo.Revocation{By: &p.UserID, Reason: revokerReason(p), Now: s.now()})
}

// passwordPolicyError — ошибка поля, если пароль не проходит политику FR-AU-1.
func passwordPolicyError(field, password string, policy auth.Policy) error {
	err := auth.ValidatePassword(password, policy.PasswordMinLength)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, auth.ErrPasswordTooShort):
		return apierr.FieldErrors(map[string]string{field: "too_short"}).
			WithDetails(map[string]any{"fields": map[string]string{field: "too_short"}, "min_length": policy.PasswordMinLength})
	default:
		return apierr.FieldErrors(map[string]string{field: "too_long"})
	}
}

func notFound(err error) error {
	if errors.Is(err, repo.ErrNotFound) {
		return apierr.ErrNotFound
	}
	return err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
