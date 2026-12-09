package apierr

import "net/http"

// Ошибки импорта вопросов (разд. 4.5 требований). Ошибки строк файла — не ошибки запроса:
// они показываются в предпросмотре, а запрос на сохранение отклоняется ErrImportHasErrors.
var (
	// Файл не годится целиком; details.code — importer.Code* (not_spreadsheet, zip_unsafe_path, …).
	ErrImportFile = New(http.StatusUnprocessableEntity, "import_file_invalid", "Файл не удалось принять")
	// Исходный файл удалён с диска: загрузите его заново.
	ErrImportFileGone = New(http.StatusConflict, "import_file_gone", "Исходный файл импорта удалён, загрузите его заново")
	// Импорт уже загружен или отменён.
	ErrImportNotPending = New(http.StatusConflict, "import_not_pending", "Этот импорт уже загружен или отменён")
	// У строк, которые не исключены, остались ошибки; details.rows — сколько строк.
	ErrImportHasErrors = New(http.StatusConflict, "import_has_errors", "В файле остались строки с ошибками: исправьте файл или исключите строки")
	// Все строки исключены или пропускаются: сохранять нечего.
	ErrImportEmpty = New(http.StatusUnprocessableEntity, "import_empty", "Нет строк для загрузки")
	// Строку не удалось сохранить, хотя предпросмотр был чистым: данные изменили параллельно.
	// details.row — номер строки; ничего не сохранено.
	ErrImportRowFailed = New(http.StatusConflict, "import_row_failed", "Строку не удалось сохранить, данные изменились. Загрузка отменена, повторите её")
)
