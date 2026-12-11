package apierr

import "net/http"

// ErrExportTooLarge — в выгрузке больше строк, чем собирается сразу; фоновая выгрузка больших
// отчётов — FR-RE-4 (v1.1), до неё отбор нужно сузить (решение 124).
var ErrExportTooLarge = New(http.StatusConflict, "export_too_large", "Слишком много строк для выгрузки: сузьте отбор")
