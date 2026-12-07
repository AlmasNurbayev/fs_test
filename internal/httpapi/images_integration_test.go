//go:build integration

// Интеграционные тесты картинок вопросов (FR-IMG-1, FR-IMG-3, FR-IMG-4, FR-OWN-5, FR-Q-5,
// FR-Q-7).
package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"maps"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"
)

func init() {
	for _, mime := range []string{"image/png", "image/jpeg", "image/gif", "image/webp"} {
		openapi3filter.RegisterBodyDecoder(mime, openapi3filter.FileBodyDecoder)
	}
}

// pngFile — PNG со случайными точками: у каждого вызова своё содержимое.
func pngFile(t *testing.T) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 8, 4))
	for i := range img.Pix {
		img.Pix[i] = byte(rand.IntN(256))
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (c *client) upload(owner, name string, data []byte) resp {
	c.e.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		c.e.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return c.send(http.MethodPost, "/images?owner="+owner, b.Bytes(), "Content-Type", w.FormDataContentType())
}

func TestImages(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "img"+tag, "Клиент картинок "+tag)
	author := e.staff(adm, []string{"author"}, nil)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})
	clientOwner := "client:" + itoa(own)

	id := func(r resp, status int) int64 {
		t.Helper()
		expect(t, r, status, "")
		return int64(r.body["id"].(float64))
	}
	fileError := func(r resp, code string) {
		t.Helper()
		expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
		if got := r.body["details"].(map[string]any)["fields"].(map[string]any)["file"]; got != code {
			t.Fatalf("fields.file = %v, ожидалось %s", got, code)
		}
	}

	// Загрузка: тип — по содержимому, тот же файл владельца не дублируется.
	data := pngFile(t)
	r := author.upload("org", "схема.jpg", data)
	first := id(r, http.StatusCreated)
	if r.body["mime"] != "image/png" || r.body["width"] != float64(8) || r.body["height"] != float64(4) ||
		r.body["size_bytes"] != float64(len(data)) || r.body["owner_client_id"] != nil {
		t.Fatalf("картинка: %v", r.body)
	}
	if again := id(author.upload("org", "копия.png", data), http.StatusOK); again != first {
		t.Fatalf("повторная загрузка: %d вместо %d", again, first)
	}
	// У другого владельца — своя запись того же файла (FR-OWN-5).
	foreign := id(author.upload(clientOwner, "схема.png", data), http.StatusCreated)
	if foreign == first {
		t.Fatal("картинка разделена между владельцами")
	}

	// Проверки файла (FR-IMG-3, FR-IMG-4).
	fileError(author.upload("org", "x.png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)), "not_image")
	fileError(author.upload("org", "x.png", []byte("обычный текст")), "not_image")
	big := append(pngFile(t), make([]byte, 2<<20)...)
	fileError(author.upload("org", "x.png", big), "too_large")
	fileError(author.upload("org", "x.png", append(big, make([]byte, 1<<20)...)), "too_large")
	// Предел стороны — по ширине и по высоте.
	sized := func(w, h int) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	expect(t, author.upload(clientOwner, "x.png", sized(2000, 2000)), http.StatusCreated, "")
	fileError(author.upload("org", "x.png", sized(2001, 1)), "side_too_large")
	fileError(author.upload("org", "x.png", sized(1, 2001)), "side_too_large")

	// Отдача: содержимое, ETag, повторный запрос — 304; права проверяются всегда.
	path := "/images/" + itoa(first)
	r = author.do(http.MethodGet, path, nil)
	expect(t, r, http.StatusOK, "")
	etag := r.header.Get("ETag")
	if !bytes.Equal(r.raw, data) || etag == "" || r.header.Get("Content-Type") != "image/png" ||
		r.header.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("отдача: %v", r.header)
	}
	if r = author.do(http.MethodGet, path, nil, "If-None-Match", etag); r.status != http.StatusNotModified || len(r.raw) != 0 {
		t.Fatalf("повторный запрос: %d", r.status)
	}
	expect(t, mgr.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	expect(t, mgr.do(http.MethodGet, path, nil, "If-None-Match", etag), http.StatusForbidden, "forbidden")
	expect(t, mgr.upload("org", "x.png", pngFile(t)), http.StatusForbidden, "forbidden")
	expect(t, e.client().do(http.MethodGet, path, nil), http.StatusUnauthorized, "unauthenticated")
	expect(t, author.do(http.MethodGet, "/images/999999999", nil), http.StatusNotFound, "not_found")

	// Картинки вопроса: порядок, чужие и несуществующие не принимаются.
	topic := id(author.do(http.MethodPost, "/topics", map[string]any{"name": "Картинки " + tag}), http.StatusCreated)
	body := func(images ...int64) map[string]any {
		if images == nil {
			images = []int64{}
		}
		return map[string]any{
			"topic_id": topic, "type": "single", "text": "Что на картинке? " + tag, "is_active": true, "image_ids": images,
			"options": []map[string]any{{"text": "А", "is_correct": true}, {"text": "Б", "is_correct": false}},
		}
	}
	imageIDs := func(r resp) (ids []int64) {
		for _, i := range r.body["images"].([]any) {
			ids = append(ids, int64(i.(map[string]any)["id"].(float64)))
		}
		return ids
	}
	second := id(author.upload("org", "вторая.png", pngFile(t)), http.StatusCreated)
	expect(t, author.do(http.MethodPost, "/questions", body(foreign)), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, author.do(http.MethodPost, "/questions", body(999999999)), http.StatusUnprocessableEntity, "validation_failed")

	r = author.do(http.MethodPost, "/questions", body(second, first))
	q := id(r, http.StatusCreated)
	qpath := "/questions/" + itoa(q)
	if !slices.Equal(imageIDs(r), []int64{second, first}) || r.body["images_count"] != float64(2) {
		t.Fatalf("картинки вопроса: %v", r.body)
	}
	plain := id(author.do(http.MethodPost, "/questions", body()), http.StatusCreated)

	// Фильтр «есть картинка» (FR-Q-5).
	for filter, want := range map[string]int64{"true": q, "false": plain} {
		r = author.do(http.MethodGet, "/questions?topic_id="+itoa(topic)+"&has_image="+filter, nil)
		expect(t, r, http.StatusOK, "")
		items := r.body["items"].([]any)
		if len(items) != 1 || int64(items[0].(map[string]any)["id"].(float64)) != want {
			t.Fatalf("has_image=%s: %v", filter, r.body)
		}
	}

	// Копия получает те же картинки; снятая картинка остаётся, пока нужна копии.
	clone := id(author.do(http.MethodPost, qpath+"/clone", nil), http.StatusCreated)
	r = author.do(http.MethodPut, qpath, body(first))
	expect(t, r, http.StatusOK, "")
	if !slices.Equal(imageIDs(r), []int64{first}) {
		t.Fatalf("после снятия: %v", r.body)
	}
	expect(t, author.do(http.MethodGet, "/images/"+itoa(second), nil), http.StatusOK, "")
	// Удалили копию — вторая картинка больше никому не нужна и удаляется.
	expect(t, author.do(http.MethodDelete, "/questions/"+itoa(clone), nil), http.StatusNoContent, "")
	expect(t, author.do(http.MethodGet, "/images/"+itoa(second), nil), http.StatusNotFound, "not_found")
	expect(t, author.do(http.MethodGet, path, nil), http.StatusOK, "")

	// У использованного вопроса картинки не меняются (FR-Q-7).
	if _, err := e.pool.Exec(context.Background(), `UPDATE questions SET first_used_at = now() WHERE id = $1`, q); err != nil {
		t.Fatal(err)
	}
	third := id(author.upload("org", "третья.png", pngFile(t)), http.StatusCreated)
	for _, images := range [][]int64{{}, {third}, {first, third}} {
		expect(t, author.do(http.MethodPut, qpath, body(images...)), http.StatusConflict, "question_used")
	}
	off := maps.Clone(body(first))
	off["is_active"] = false
	expect(t, author.do(http.MethodPut, qpath, off), http.StatusOK, "")

	// Массовое удаление убирает и ставшие ненужными картинки.
	r = author.do(http.MethodPut, "/questions/"+itoa(plain), body(third))
	expect(t, r, http.StatusOK, "")
	expect(t, author.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "delete", "ids": []int64{plain}}), http.StatusOK, "")
	expect(t, author.do(http.MethodGet, "/images/"+itoa(third), nil), http.StatusNotFound, "not_found")

	// Загруженная, но не прикреплённая картинка не мешает удалить клиента; у клиента в архиве
	// картинки не загружают (FR-ARC-1).
	spare := newClient(t, adm, "imd"+tag, "Лишний клиент "+tag)
	orphan := id(author.upload("client:"+itoa(spare), "x.png", pngFile(t)), http.StatusCreated)
	expect(t, adm.do(http.MethodDelete, "/clients/"+itoa(spare), nil), http.StatusNoContent, "")
	expect(t, author.do(http.MethodGet, "/images/"+itoa(orphan), nil), http.StatusNotFound, "not_found")
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(own), map[string]any{"code": "img" + tag, "name": "Клиент картинок " + tag, "is_active": false}),
		http.StatusOK, "")
	expect(t, author.upload(clientOwner, "x.png", pngFile(t)), http.StatusConflict, "client_archived")
}
