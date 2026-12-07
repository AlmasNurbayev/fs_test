package apierr

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestFromDB(t *testing.T) {
	wrapped := fmt.Errorf("repo: %w", &pgconn.PgError{Code: "23505", ConstraintName: "users_login_uq"})
	got := FromDB(wrapped)
	if got == nil || got.Code != ErrAlreadyExists.Code {
		t.Fatalf("FromDB(users_login_uq) = %v", got)
	}
	if !errors.Is(got, wrapped) {
		t.Error("причина должна сохраняться для лога")
	}
	if ErrAlreadyExists.Unwrap() != nil {
		t.Error("общая ошибка не должна меняться при WithCause")
	}

	if got := FromDB(&pgconn.PgError{Code: "23505", ConstraintName: "examinees_client_personnel_no_uq"}); got == nil ||
		got.Code != ErrPersonnelNoTaken.Code {
		t.Fatalf("FromDB(examinees_client_personnel_no_uq) = %v", got)
	}

	if FromDB(&pgconn.PgError{Code: "23514", ConstraintName: "attempts_status_ck"}) != nil {
		t.Error("внутренние CHECK не показываются пользователю")
	}
	if FromDB(errors.New("not a db error")) != nil {
		t.Error("ошибка не из БД должна давать nil")
	}
}
