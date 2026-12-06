package apierr

import "net/http"

// Ошибки входа, сессий и пользователей (FR-AU-*, FR-ROLE-*).
var (
	// Одинакова для неверного пароля, несуществующего и заблокированного пользователя (FR-AU-4).
	ErrInvalidCredentials     = New(http.StatusUnauthorized, "invalid_credentials", "Неверный логин или пароль")
	ErrLoginLocked            = New(http.StatusTooManyRequests, "login_locked", "Слишком много неудачных попыток входа, повторите позже")
	ErrCSRF                   = New(http.StatusForbidden, "csrf_failed", "Запрос отклонён: нет заголовка X-Requested-With или чужой Origin")
	ErrSessionIsCurrent       = New(http.StatusConflict, "session_is_current", "Текущую сессию завершает выход из системы")
	ErrWrongPassword          = New(http.StatusUnprocessableEntity, "wrong_password", "Текущий пароль указан неверно")
	ErrLastAdmin              = New(http.StatusConflict, "last_admin", "Нельзя оставить систему без активного администратора")
	ErrSelfModify             = New(http.StatusConflict, "cannot_modify_self", "Нельзя снять с себя роль администратора или заблокировать себя")
	ErrNotStaffUser           = New(http.StatusConflict, "user_not_staff", "Тестируемые и представители клиента изменяются в разделе клиентов")
	ErrPasswordChangeRequired = New(http.StatusForbidden, "password_change_required", "Сначала смените пароль")
	ErrUnknownClient          = New(http.StatusUnprocessableEntity, "unknown_client", "Клиент не найден")
)
