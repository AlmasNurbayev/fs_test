package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
)

// Имена cookie сессии. Префикс __Host- браузер принимает только с Secure, Path=/ и без
// Domain — так cookie не подменить с поддомена. Без HTTPS (локальная разработка) — без префикса.
const (
	cookieSecureName = "__Host-fs_session"
	cookieDevName    = "fs_session"
)

// Authenticator — проверка токена сессии.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (*auth.Principal, error)
}

type principalKey struct{}

// PrincipalFrom — пользователь запроса или nil.
func PrincipalFrom(ctx context.Context) *auth.Principal {
	p, _ := ctx.Value(principalKey{}).(*auth.Principal)
	return p
}

func withPrincipal(ctx context.Context, p *auth.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

type sessionCookie struct {
	name   string
	secure bool
}

func newSessionCookie(secure bool) sessionCookie {
	if secure {
		return sessionCookie{name: cookieSecureName, secure: true}
	}
	return sessionCookie{name: cookieDevName}
}

// Secure выключается только при COOKIE_SECURE=false — для локальной разработки по http.
func (c sessionCookie) set(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure задаётся конфигурацией (COOKIE_SECURE)
		Name: c.name, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (c sessionCookie) clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure задаётся конфигурацией (COOKIE_SECURE)
		Name: c.name, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteLaxMode,
	})
}

// Session находит сессию по cookie и кладёт пользователя в контекст (FR-AU-2).
// Сессия проверяется по базе в каждом запросе, поэтому отзыв действует сразу.
func Session(a Authenticator, c sessionCookie) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ck, err := r.Cookie(c.name)
			if err != nil || ck.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			p, err := a.Authenticate(r.Context(), ck.Value)
			if err != nil {
				WriteError(w, r, err)
				return
			}
			if p == nil {
				next.ServeHTTP(w, r)
				return
			}
			ctx := withPrincipal(r.Context(), p)
			ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("user_id", p.UserID))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAuth пропускает только запросы с действующей сессией.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if PrincipalFrom(r.Context()) == nil {
			WriteError(w, r, apierr.ErrUnauthenticated)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequirePasswordChanged не пускает дальше, пока пользователь не сменил пароль, заданный
// не им самим (FR-AU-8). Профиль, смена пароля и выход доступны и до смены.
func RequirePasswordChanged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// По ссылке пароля не вводят — и менять его там не требуют.
		if p := PrincipalFrom(r.Context()); p != nil && p.MustChangePassword && !p.ViaLink() {
			WriteError(w, r, apierr.ErrPasswordChangeRequired)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireFullSession не пускает сессию по одноразовой ссылке: ей доступны только профиль,
// язык, своё назначение и выход (FR-AS-4).
func RequireFullSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if PrincipalFrom(r.Context()).ViaLink() {
			WriteError(w, r, apierr.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequirePerm пропускает только пользователей с правом из матрицы (FR-ROLE-1).
// Область видимости по клиентам проверяет сервис.
func RequirePerm(perm auth.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !PrincipalFrom(r.Context()).Can(perm) {
				WriteError(w, r, apierr.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
