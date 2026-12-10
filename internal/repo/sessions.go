package repo

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
)

// Причины отзыва сессии — совпадают с auth_sessions_revoke_ck.
const (
	RevokeLogout         = "logout"
	RevokeUser           = "user"
	RevokeAdmin          = "admin"
	RevokeManager        = "manager"
	RevokePasswordChange = "password_change"
	RevokeUserBlocked    = "user_blocked"
)

// NewSession — данные новой сессии.
type NewSession struct {
	UserID    int64
	TokenHash []byte
	Now       time.Time
	ExpiresAt time.Time
	IP        *netip.Addr
	UserAgent string
	LinkID    *int64 // вход по одноразовой ссылке
}

// CreateSession сохраняет сессию; в базе только хеш токена (FR-AU-2).
func CreateSession(ctx context.Context, q db.DBTX, s NewSession) (int64, error) {
	var ua *string
	if s.UserAgent != "" {
		ua = &s.UserAgent
	}
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO auth_sessions (user_id, token_hash, created_at, last_seen_at, expires_at, ip, user_agent, access_link_id)
		VALUES ($1, $2, $3, $3, $4, $5, $6, $7) RETURNING id`,
		s.UserID, s.TokenHash, s.Now, s.ExpiresAt, s.IP, ua, s.LinkID).Scan(&id)
	return id, err
}

// SessionPrincipal — сессия по токену вместе с пользователем, ролями и клиентами.
type SessionPrincipal struct {
	State     auth.SessionState
	Principal auth.Principal
}

// FindSession находит сессию по хешу токена — один запрос на каждый запрос API.
func FindSession(ctx context.Context, q db.DBTX, tokenHash []byte) (SessionPrincipal, error) {
	var (
		sp      SessionPrincipal
		revoked *time.Time
		roles   []string
	)
	err := q.QueryRow(ctx, `
		SELECT s.id, s.last_seen_at, s.expires_at, s.revoked_at,
		       u.id, u.login, u.full_name, u.email, u.preferred_lang, u.is_active, u.must_change_password,
		       coalesce((SELECT array_agg(r.role ORDER BY r.role) FROM user_roles r WHERE r.user_id = u.id), '{}'),
		       coalesce((SELECT array_agg(c.client_id ORDER BY c.client_id) FROM user_clients c WHERE c.user_id = u.id), '{}'),
		       coalesce((SELECT l.assignment_id FROM access_links l WHERE l.id = s.access_link_id), 0),
		       coalesce(s.access_link_id, 0),
		       EXISTS (SELECT 1 FROM attempts t WHERE t.access_link_id = s.access_link_id AND t.status = 'finished')
		FROM auth_sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1`, tokenHash,
	).Scan(&sp.Principal.SessionID, &sp.State.LastSeenAt, &sp.State.ExpiresAt, &revoked,
		&sp.Principal.UserID, &sp.Principal.Login, &sp.Principal.FullName, &sp.Principal.Email,
		&sp.Principal.PreferredLang, &sp.State.UserActive, &sp.Principal.MustChangePassword, &roles, &sp.Principal.ClientIDs, &sp.Principal.LinkAssignmentID, &sp.Principal.LinkID,
		&sp.State.ResultOnly)
	if errors.Is(err, pgx.ErrNoRows) {
		return sp, ErrNotFound
	}
	sp.State.Revoked = revoked != nil
	for _, r := range roles {
		sp.Principal.Roles = append(sp.Principal.Roles, auth.Role(r))
	}
	return sp, err
}

// TouchSession обновляет время последней активности.
func TouchSession(ctx context.Context, q db.DBTX, id int64, now time.Time) error {
	_, err := q.Exec(ctx, `UPDATE auth_sessions SET last_seen_at = $2 WHERE id = $1 AND last_seen_at < $2`, id, now)
	return err
}

// Session — строка списка сессий (FR-AU-7).
type Session struct {
	ID         int64
	ViaLink    bool
	IP         *netip.Addr
	UserAgent  *string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// ListActiveSessions — действующие сессии пользователя, по последней активности.
func ListActiveSessions(ctx context.Context, q db.DBTX, userID int64, now time.Time, idle time.Duration) ([]Session, error) {
	rows, err := q.Query(ctx, `
		SELECT id, access_link_id IS NOT NULL, ip, user_agent, created_at, last_seen_at, expires_at
		FROM auth_sessions
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > $2 AND last_seen_at > $3
		ORDER BY last_seen_at DESC, id DESC`,
		userID, now, now.Add(-idle))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Session, error) {
		var s Session
		return s, r.Scan(&s.ID, &s.ViaLink, &s.IP, &s.UserAgent, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt)
	})
}

// Revocation — кто, когда и почему отзывает (FR-AU-7).
type Revocation struct {
	By     *int64 // nil — система
	Reason string
	Now    time.Time
}

// RevokeSession отзывает сессию пользователя. Возвращает ErrNotFound, если сессии
// у этого пользователя нет; уже отозванная сессия не меняется и ошибкой не считается.
func RevokeSession(ctx context.Context, q db.DBTX, userID, sessionID int64, r Revocation) error {
	var exists bool
	err := q.QueryRow(ctx, `
		WITH upd AS (
			UPDATE auth_sessions SET revoked_at = $3, revoked_by = $4, revoke_reason = $5
			WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
		)
		SELECT EXISTS (SELECT 1 FROM auth_sessions WHERE id = $1 AND user_id = $2)`,
		sessionID, userID, r.Now, r.By, r.Reason).Scan(&exists)
	if err == nil && !exists {
		return ErrNotFound
	}
	return err
}

// RevokeUserSessions отзывает все незавершённые сессии пользователя, кроме except (0 — все).
func RevokeUserSessions(ctx context.Context, q db.DBTX, userID, except int64, r Revocation) (int64, error) {
	tag, err := q.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = $3, revoked_by = $4, revoke_reason = $5
		WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL AND expires_at > $3`,
		userID, except, r.Now, r.By, r.Reason)
	return tag.RowsAffected(), err
}
