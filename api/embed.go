// Package api хранит спецификацию OpenAPI (NFR-M-1), встроенную в бинарник:
// её отдаёт API для Swagger UI, по ней тесты сверяют запросы и ответы.
package api

import _ "embed"

// Spec — содержимое openapi.yaml.
//
//go:embed openapi.yaml
var Spec []byte
