package httpapi

import (
	"net/http"
	"net/netip"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type authHandlers struct {
	svc     *service.Auth
	cookie  sessionCookie
	limiter *rateLimiter[netip.Addr]
	links   *rateLimiter[netip.Addr] // вход по ссылке: за одним адресом может быть целая учебная группа
}

// login — POST /auth/login (FR-AU-1, FR-AU-2, FR-AU-4).
func (h *authHandlers) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFrom(r.Context())
	if ok, retry := h.limiter.allow(ip); !ok {
		WriteError(w, r, apierr.ErrTooManyRequests.WithRetryAfter(retry))
		return
	}
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.Login == "" || req.Password == "" {
		WriteError(w, r, apierr.ErrInvalidCredentials)
		return
	}
	res, err := h.svc.Login(r.Context(), service.LoginInput{
		Login: req.Login, Password: req.Password, IP: ip, UserAgent: r.UserAgent(),
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	h.cookie.set(w, res.Token, res.ExpiresAt)
	WriteJSON(w, http.StatusOK, toMe(res.Principal))
}

// link — POST /auth/link: вход по одноразовой ссылке (FR-AS-4). Токен — только в теле:
// в адресе он осел бы в логах.
func (h *authHandlers) link(w http.ResponseWriter, r *http.Request) {
	ip := clientIPFrom(r.Context())
	if ok, retry := h.links.allow(ip); !ok {
		WriteError(w, r, apierr.ErrTooManyRequests.WithRetryAfter(retry))
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	res, err := h.svc.LoginByLink(r.Context(), service.LinkInput{Token: req.Token, IP: ip, UserAgent: r.UserAgent()})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	h.cookie.set(w, res.Token, res.ExpiresAt)
	WriteJSON(w, http.StatusOK, toMe(res.Principal))
}

// logout — POST /auth/logout.
func (h *authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Logout(r.Context(), PrincipalFrom(r.Context())); err != nil {
		WriteError(w, r, err)
		return
	}
	h.cookie.clear(w)
	w.WriteHeader(http.StatusNoContent)
}

// me — GET /me.
func (h *authHandlers) me(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, toMe(PrincipalFrom(r.Context())))
}

// changePassword — PUT /me/password.
func (h *authHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.ChangePassword(r.Context(), PrincipalFrom(r.Context()), req.Current, req.New); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// preferences — PUT /me/preferences.
func (h *authHandlers) preferences(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Lang string `json:"lang"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.SetPreferredLang(r.Context(), PrincipalFrom(r.Context()), req.Lang); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sessions — GET /auth/sessions.
func (h *authHandlers) sessions(w http.ResponseWriter, r *http.Request) {
	p := PrincipalFrom(r.Context())
	list, err := h.svc.ListSessions(r.Context(), p.UserID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toSessions(list, p.SessionID))
}

// revokeSession — DELETE /auth/sessions/{sessionId}.
func (h *authHandlers) revokeSession(w http.ResponseWriter, r *http.Request) {
	sid, err := pathID(r, "sessionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.svc.RevokeOwnSession(r.Context(), PrincipalFrom(r.Context()), sid); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// revokeOthers — POST /auth/sessions/revoke-others.
func (h *authHandlers) revokeOthers(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.RevokeOtherSessions(r.Context(), PrincipalFrom(r.Context()))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, revokedDTO{Revoked: n})
}
