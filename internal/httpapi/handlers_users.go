package httpapi

import (
	"net/http"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type userHandlers struct {
	users *service.Users
	auth  *service.Auth
}

type userFieldsReq struct {
	FullName  string      `json:"full_name"`
	Email     *string     `json:"email"`
	Roles     []auth.Role `json:"roles"`
	ClientIDs []int64     `json:"client_ids"`
}

func (f userFieldsReq) fields() service.UserFields {
	return service.UserFields{FullName: f.FullName, Email: f.Email, Roles: f.Roles, ClientIDs: f.ClientIDs}
}

// list — GET /users.
func (h *userHandlers) list(w http.ResponseWriter, r *http.Request) {
	limit, err := queryInt(r, "limit", 50, 1, 200)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	offset, err := queryInt(r, "offset", 0, 0, 1<<30)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	active, err := queryBool(r, "is_active")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	role := auth.Role(r.URL.Query().Get("role"))
	if role != "" && !role.Valid() {
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "role"}))
		return
	}
	q := r.URL.Query().Get("q")
	if len([]rune(q)) > 200 {
		WriteError(w, r, apierr.ErrBadRequest.WithDetails(map[string]any{"param": "q"}))
		return
	}
	users, total, err := h.users.List(r.Context(), PrincipalFrom(r.Context()), repo.UserFilter{
		Query: q, Role: role, IsActive: active, Limit: limit, Offset: offset,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	out := userListDTO{Items: make([]userDTO, 0, len(users)), Total: total}
	for _, u := range users {
		out.Items = append(out.Items, toUser(u))
	}
	WriteJSON(w, http.StatusOK, out)
}

// create — POST /users.
func (h *userHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		userFieldsReq
		Login    string  `json:"login"`
		Password *string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	u, generated, err := h.users.Create(r.Context(), PrincipalFrom(r.Context()), service.NewUserInput{
		UserFields: req.fields(), Login: req.Login, Password: req.Password,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, userCreatedDTO{User: toUser(u), GeneratedPassword: generated})
}

// get — GET /users/{userId}.
func (h *userHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "userId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	u, err := h.users.Get(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toUser(u))
}

// update — PUT /users/{userId}.
func (h *userHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "userId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		userFieldsReq
		IsActive *bool `json:"is_active"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	if req.IsActive == nil {
		WriteError(w, r, apierr.FieldErrors(map[string]string{"is_active": "required"}))
		return
	}
	u, err := h.users.Update(r.Context(), PrincipalFrom(r.Context()), id, service.UpdateUserInput{
		UserFields: req.fields(), IsActive: *req.IsActive,
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toUser(u))
}

// resetPassword — PUT /users/{userId}/password.
func (h *userHandlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "userId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var req struct {
		Password *string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		WriteError(w, r, err)
		return
	}
	generated, err := h.users.ResetPassword(r.Context(), PrincipalFrom(r.Context()), id, req.Password)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, passwordResetDTO{GeneratedPassword: generated})
}

// sessions — GET /users/{userId}/sessions.
func (h *userHandlers) sessions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "userId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	p := PrincipalFrom(r.Context())
	list, err := h.auth.ListUserSessions(r.Context(), p, id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toSessions(list, p.SessionID))
}

// revokeSession — DELETE /users/{userId}/sessions/{sessionId}.
func (h *userHandlers) revokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "userId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	sid, err := pathID(r, "sessionId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if err := h.auth.RevokeUserSession(r.Context(), PrincipalFrom(r.Context()), id, sid); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// revokeAll — DELETE /users/{userId}/sessions.
func (h *userHandlers) revokeAll(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "userId")
	if err != nil {
		WriteError(w, r, err)
		return
	}
	n, err := h.auth.RevokeAllUserSessions(r.Context(), PrincipalFrom(r.Context()), id)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, revokedDTO{Revoked: n})
}
