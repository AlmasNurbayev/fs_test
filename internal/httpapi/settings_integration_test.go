//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"
)

func init() {
	openapi3filter.RegisterBodyDecoder("application/pdf", openapi3filter.FileBodyDecoder)
}

func (c *client) putLogo(data []byte) resp {
	c.e.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, err := w.CreateFormFile("file", "logo")
	if err != nil {
		c.e.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return c.send(http.MethodPut, "/settings/organizer/logo", b.Bytes(), "Content-Type", w.FormDataContentType())
}

// TestOrganizer — реквизиты и логотип организатора, образец PDF (FR-RE-2, FR-RE-7).
func TestOrganizer(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	// Настройка общая для всех тестов: в конце возвращается пустой.
	t.Cleanup(func() {
		_, _ = e.pool.Exec(ctx, `UPDATE settings SET value = '{}' WHERE key = 'organizer_requisites'`)
	})

	// Только администратор.
	manager := e.staff(adm, []string{"manager"}, nil)
	expect(t, manager.do(http.MethodGet, "/settings/organizer", nil), http.StatusForbidden, "forbidden")
	expect(t, manager.do(http.MethodGet, "/settings/organizer/sample", nil), http.StatusForbidden, "forbidden")
	expect(t, manager.putLogo(pngFile(t)), http.StatusForbidden, "forbidden")

	// Название и реквизиты; пределы.
	r := adm.do(http.MethodPut, "/settings/organizer", map[string]string{"name": "  ТОО «Әлем»  ", "requisites": "БИН 123\r\nАлматы"})
	expect(t, r, http.StatusOK, "")
	if r.body["name"] != "ТОО «Әлем»" || r.body["requisites"] != "БИН 123\nАлматы" || r.body["logo"] != nil {
		t.Fatalf("реквизиты: %v", r.body)
	}
	r = adm.do(http.MethodPut, "/settings/organizer", map[string]string{"name": "a\nb", "requisites": string(bytes.Repeat([]byte("x\n"), 20))})
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	if f := r.body["details"].(map[string]any)["fields"].(map[string]any); f["name"] != "invalid" || f["requisites"] != "too_long" {
		t.Fatalf("ошибки полей: %v", f)
	}

	// Логотип: только PNG или JPEG.
	var gifData bytes.Buffer
	_ = gif.Encode(&gifData, image.NewPaletted(image.Rect(0, 0, 4, 4), []color.Color{color.Black, color.White}), nil)
	r = adm.putLogo(gifData.Bytes())
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	if f := r.body["details"].(map[string]any)["fields"].(map[string]any); f["file"] != "logo_format" {
		t.Fatalf("GIF: %v", f)
	}
	expect(t, adm.do(http.MethodGet, "/settings/organizer/logo", nil), http.StatusNotFound, "not_found")
	first := pngFile(t)
	r = adm.putLogo(first)
	expect(t, r, http.StatusOK, "")
	logo := r.body["logo"].(map[string]any)
	oldID := int64(logo["id"].(float64))
	if logo["mime"] != "image/png" || r.body["name"] != "ТОО «Әлем»" {
		t.Fatalf("логотип: %v", r.body)
	}
	r = adm.do(http.MethodGet, "/settings/organizer/logo", nil)
	expect(t, r, http.StatusOK, "")
	if !bytes.Equal(r.raw, first) {
		t.Fatal("логотип отдан не тот")
	}
	// Логотип в шапке админки — любому сотруднику, реквизиты — по-прежнему только администратору.
	r = manager.do(http.MethodGet, "/settings/organizer/logo", nil)
	expect(t, r, http.StatusOK, "")
	if !bytes.Equal(r.raw, first) {
		t.Fatal("менеджеру логотип отдан не тот")
	}

	// Образец PDF с логотипом.
	r = adm.do(http.MethodGet, "/settings/organizer/sample", nil)
	expect(t, r, http.StatusOK, "")
	if r.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.raw, []byte("%PDF-")) ||
		r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("образец: %v %q", r.header, r.raw[:min(len(r.raw), 10)])
	}
	if !pdfImage.Match(r.raw) {
		t.Error("логотип не встроен в PDF")
	}

	// Новый логотип заменяет прежний, прежний удаляется; логотип не удаляется чисткой картинок.
	r = adm.putLogo(pngFile(t))
	expect(t, r, http.StatusOK, "")
	newID := int64(r.body["logo"].(map[string]any)["id"].(float64))
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM images WHERE id = ANY($1)`, []int64{oldID, newID}).Scan(&n); err != nil || n != 1 {
		t.Fatalf("картинок после замены: %d, %v", n, err)
	}

	// Без логотипа образец собирается без него.
	r = adm.do(http.MethodDelete, "/settings/organizer/logo", nil)
	expect(t, r, http.StatusOK, "")
	if r.body["logo"] != nil {
		t.Fatalf("логотип не убран: %v", r.body)
	}
	expect(t, adm.do(http.MethodDelete, "/settings/organizer/logo", nil), http.StatusOK, "")
	r = adm.do(http.MethodGet, "/settings/organizer/sample", nil)
	expect(t, r, http.StatusOK, "")
	if pdfImage.Match(r.raw) {
		t.Error("в PDF остался логотип")
	}
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE entity = 'settings.organizer' AND user_id =
		(SELECT id FROM users WHERE login = $1)`, login).Scan(&n); err != nil || n != 4 {
		t.Fatalf("журнал действий: %d, %v", n, err)
	}
}
