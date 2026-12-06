// Package apierr описывает ошибки API в формате { "code", "message", "details" }.
//
// Фронтенд показывает текст по code из своих i18n-ресурсов; message — запасной текст
// для разработчика и логов.
package apierr

import (
	"errors"
	"fmt"
	"net/http"
)

// Error — ошибка, которую можно показать клиенту.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
	// RetryAfter — через сколько секунд повторить (заголовок Retry-After у 429 и 503).
	RetryAfter int `json:"-"`
	cause      error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// New создаёт ошибку API.
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// WithDetails возвращает копию ошибки с деталями (например, ошибки полей формы).
func (e *Error) WithDetails(details any) *Error {
	c := *e
	c.Details = details
	return &c
}

// WithRetryAfter возвращает копию ошибки с заголовком Retry-After.
func (e *Error) WithRetryAfter(seconds int) *Error {
	c := *e
	c.RetryAfter = seconds
	return &c
}

// FieldErrors — ошибка проверки полей: details = { "fields": { "поле": "код" } }.
func FieldErrors(fields map[string]string) *Error {
	return ErrValidation.WithDetails(map[string]any{"fields": fields})
}

// WithCause возвращает копию ошибки с исходной причиной (попадает в лог, но не клиенту).
func (e *Error) WithCause(err error) *Error {
	c := *e
	c.cause = err
	return &c
}

// Общие ошибки.
var (
	ErrBadRequest       = New(http.StatusBadRequest, "bad_request", "Некорректный запрос")
	ErrValidation       = New(http.StatusUnprocessableEntity, "validation_failed", "Проверьте заполнение полей")
	ErrUnauthenticated  = New(http.StatusUnauthorized, "unauthenticated", "Требуется вход в систему")
	ErrForbidden        = New(http.StatusForbidden, "forbidden", "Недостаточно прав")
	ErrNotFound         = New(http.StatusNotFound, "not_found", "Не найдено")
	ErrMethodNotAllowed = New(http.StatusMethodNotAllowed, "method_not_allowed", "Метод не поддерживается")
	ErrConflict         = New(http.StatusConflict, "conflict", "Конфликт с текущим состоянием данных")
	ErrTooManyRequests  = New(http.StatusTooManyRequests, "too_many_requests", "Слишком много запросов, повторите позже")
	ErrInternal         = New(http.StatusInternalServerError, "internal", "Внутренняя ошибка сервера")
	ErrUnavailable      = New(http.StatusServiceUnavailable, "unavailable", "Сервис временно недоступен")
)

// As достаёт *Error из цепочки ошибок.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
