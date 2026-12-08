package apierr

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// Ошибки, в которые переводятся нарушения ограничений БД (DB_SCHEMA.md, разд. 4).
var (
	ErrForeignOwner = New(http.StatusUnprocessableEntity, "foreign_owner_material",
		"Материал другого владельца нельзя использовать здесь")
	ErrClientMismatch = New(http.StatusUnprocessableEntity, "client_mismatch",
		"Тестирование, проект и сотрудник относятся к разным клиентам")
	ErrAttemptStarted = New(http.StatusConflict, "attempt_already_started",
		"Попытка уже начата")
	ErrOptionNotInQuestion = New(http.StatusUnprocessableEntity, "option_not_in_question",
		"Выбранный вариант не относится к вопросу")
	ErrAlreadyExists = New(http.StatusConflict, "already_exists",
		"Такое значение уже есть")
)

// constraintErrors — ограничения, нарушение которых показывается пользователю.
// Остальные CHECK защищают от ошибок в коде: сервис проверяет те же условия раньше.
var constraintErrors = map[string]*Error{
	"questions_topic_owner_fk":          ErrForeignOwner,
	"topics_parent_owner_fk":            ErrForeignOwner,
	"imports_topic_owner_fk":            ErrForeignOwner,
	"question_images_question_owner_fk": ErrForeignOwner,
	"question_images_image_owner_fk":    ErrForeignOwner,
	"test_rules_owner_allowed_ck":       ErrForeignOwner,
	"test_rules_topic_owner_fk":         ErrForeignOwner,
	"test_questions_owner_allowed_ck":   ErrForeignOwner,
	// Владельца при добавлении в набор проверяет сервис, поэтому это удаление вопроса из набора.
	"test_questions_question_owner_fk": ErrQuestionInTest,
	"tests_project_client_fk":          ErrClientMismatch,
	"assignments_test_client_fk":       ErrClientMismatch,
	"assignments_examinee_client_fk":   ErrClientMismatch,
	"attempts_one_active_uq":           ErrAttemptStarted,
	"attempts_number_uq":               ErrAttemptStarted,
	"attempt_questions_selected_ck":    ErrOptionNotInQuestion,
	"users_login_uq":                   ErrAlreadyExists,
	"topics_sibling_name_uq":           ErrAlreadyExists,
	"clients_code_uq":                  ErrAlreadyExists,
	"software_name_uq":                 ErrAlreadyExists,
	"software_short_name_uq":           ErrAlreadyExists,
	"software_versions_number_uq":      ErrAlreadyExists,
	"user_clients_client_id_fkey":      ErrUnknownClient,
	"examinees_client_personnel_no_uq": ErrPersonnelNoTaken,
}

// FromDB переводит нарушение известного ограничения в ошибку API.
// Если ошибка не из БД или ограничение не из списка, возвращает nil.
func FromDB(err error) *Error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName == "" {
		return nil
	}
	if e, ok := constraintErrors[pgErr.ConstraintName]; ok {
		return e.WithCause(err)
	}
	return nil
}
