package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/api"
)

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(api.Spec)
	if err != nil {
		t.Fatalf("спецификация не читается: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("спецификация некорректна: %v", err)
	}
	return doc
}

// Маршруты роутера и операции спецификации совпадают один к одному (NFR-M-1):
// нельзя добавить обработчик, не описав его, и описать то, чего нет.
func TestRoutesMatchSpec(t *testing.T) {
	doc := loadSpec(t)
	var inSpec []string
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			inSpec = append(inSpec, method+" /api/v1"+path)
		}
	}

	var inRouter []string
	r := NewRouter(Deps{Logger: discardLogger()}).(chi.Routes)
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api/v1/") {
			return nil // /healthz и /readyz — служебные, вне API
		}
		inRouter = append(inRouter, method+" "+strings.TrimSuffix(route, "/"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(inSpec)
	slices.Sort(inRouter)
	for _, op := range inRouter {
		if !slices.Contains(inSpec, op) {
			t.Errorf("маршрут не описан в api/openapi.yaml: %s", op)
		}
	}
	for _, op := range inSpec {
		if !slices.Contains(inRouter, op) {
			t.Errorf("в спецификации есть, в роутере нет: %s", op)
		}
	}
}

// Изменяющие операции требуют X-Requested-With — так в спецификации видно защиту от CSRF.
func TestSpecUnsafeOperationsRequireCSRFHeader(t *testing.T) {
	doc := loadSpec(t)
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if method == http.MethodGet {
				continue
			}
			found := false
			for _, p := range append(slices.Clone(item.Parameters), op.Parameters...) {
				if p.Value != nil && p.Value.In == "header" && p.Value.Name == "X-Requested-With" && p.Value.Required {
					found = true
				}
			}
			if !found {
				t.Errorf("%s %s: нет обязательного заголовка X-Requested-With", method, path)
			}
		}
	}
}
