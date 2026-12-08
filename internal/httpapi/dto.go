package httpapi

import (
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Типы ответов — по схемам api/openapi.yaml. Время — всегда в UTC.

type clientScopeDTO struct {
	All       bool    `json:"all"`
	ClientIDs []int64 `json:"client_ids"`
}

type meDTO struct {
	ID            int64             `json:"id"`
	Login         string            `json:"login"`
	FullName      string            `json:"full_name"`
	Email         *string           `json:"email"`
	Roles         []auth.Role       `json:"roles"`
	Permissions   []auth.Permission `json:"permissions"`
	ClientScope   clientScopeDTO    `json:"client_scope"`
	PreferredLang string            `json:"preferred_lang"`
	// MustChangePassword — фронтенд сразу ведёт на смену пароля (FR-AU-8).
	MustChangePassword bool `json:"must_change_password"`
	// ViaLink — вход по одноразовой ссылке: доступно только своё назначение (FR-AS-4).
	ViaLink bool `json:"via_link"`
}

func toMe(p *auth.Principal) meDTO {
	all, ids := p.ClientScope()
	if ids == nil {
		ids = []int64{}
	}
	roles := p.Roles
	if roles == nil {
		roles = []auth.Role{}
	}
	return meDTO{
		ID: p.UserID, Login: p.Login, FullName: p.FullName, Email: p.Email,
		Roles: roles, Permissions: p.Permissions(),
		ClientScope:        clientScopeDTO{All: all, ClientIDs: ids},
		PreferredLang:      p.PreferredLang,
		MustChangePassword: p.MustChangePassword && !p.ViaLink(),
		ViaLink:            p.ViaLink(),
	}
}

type sessionDTO struct {
	ID         int64     `json:"id"`
	Method     string    `json:"method"`
	IP         *string   `json:"ip"`
	UserAgent  *string   `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

type sessionListDTO struct {
	Items []sessionDTO `json:"items"`
}

// toSessions — текущая сессия первой, остальные — по последней активности.
func toSessions(list []repo.Session, currentID int64) sessionListDTO {
	out := sessionListDTO{Items: make([]sessionDTO, 0, len(list))}
	for _, s := range list {
		d := sessionDTO{
			ID: s.ID, Method: "password", UserAgent: s.UserAgent,
			CreatedAt: s.CreatedAt.UTC(), LastSeenAt: s.LastSeenAt.UTC(), ExpiresAt: s.ExpiresAt.UTC(),
			Current: s.ID == currentID,
		}
		if s.ViaLink {
			d.Method = "link"
		}
		if s.IP != nil {
			ip := s.IP.String()
			d.IP = &ip
		}
		if d.Current {
			out.Items = append([]sessionDTO{d}, out.Items...)
		} else {
			out.Items = append(out.Items, d)
		}
	}
	return out
}

type revokedDTO struct {
	Revoked int64 `json:"revoked"`
}

type userDTO struct {
	ID        int64       `json:"id"`
	Login     string      `json:"login"`
	FullName  string      `json:"full_name"`
	Email     *string     `json:"email"`
	Roles     []auth.Role `json:"roles"`
	ClientIDs []int64     `json:"client_ids"`
	IsActive  bool        `json:"is_active"`
	// MustChangePassword — пользователь ещё не сменил пароль, заданный администратором.
	MustChangePassword bool       `json:"must_change_password"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func toUser(u repo.User) userDTO {
	d := userDTO{
		ID: u.ID, Login: u.Login, FullName: u.FullName, Email: u.Email,
		Roles: u.Roles, ClientIDs: u.ClientIDs, IsActive: u.IsActive, MustChangePassword: u.MustChangePassword,
		CreatedAt: u.CreatedAt.UTC(), UpdatedAt: u.UpdatedAt.UTC(),
	}
	if d.Roles == nil {
		d.Roles = []auth.Role{}
	}
	if d.ClientIDs == nil {
		d.ClientIDs = []int64{}
	}
	if u.LastLoginAt != nil {
		t := u.LastLoginAt.UTC()
		d.LastLoginAt = &t
	}
	return d
}

type userListDTO struct {
	Items []userDTO `json:"items"`
	Total int       `json:"total"`
}

type userCreatedDTO struct {
	User              userDTO `json:"user"`
	GeneratedPassword string  `json:"generated_password,omitempty"`
}

type passwordResetDTO struct {
	GeneratedPassword string `json:"generated_password,omitempty"`
}
