//go:build integration

package httpapi

import (
	"archive/zip"
	"bytes"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/xuri/excelize/v2"
)

func init() {
	// Выгрузка с картинками — ZIP: спецификация описывает его как двоичный файл.
	openapi3filter.RegisterBodyDecoder("application/zip", openapi3filter.FileBodyDecoder)
}

// FR-IMP-9: выгрузка темы загружается обратно в ту же тему и обновляет, а не дублирует вопросы.
func TestTopicExport(t *testing.T) {
	w := newImportWorld(t)
	png := pngFile(t)
	z := zipFile(t, map[string][]byte{
		"вопросы.xlsx": xlsxFile(t,
			importRow("С картинкой", 1, map[string]any{"Картинка": "схема.png", "Вопрос (каз)": "Суретпен", "Ответ 1 (каз)": "Бір", "Ответ 2 (каз)": "Екі", "Ответ 3 (каз)": "Үш"}),
			importRow("Отключённый", "1;3", map[string]any{"Активен": "нет", "Баллы": "2,5"}),
		),
		"images/схема.png": png,
	})
	r := w.adm.importUpload(w.form("add", nil), "вопросы.zip", z)
	expect(t, r, http.StatusCreated, "")
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
	before := w.questions(w.topic)

	exp := w.adm.do(http.MethodGet, "/topics/"+itoa(w.topic)+"/export", nil)
	expect(t, exp, http.StatusOK, "")
	if ct := exp.header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("тип: %s", ct)
	}
	_, params, err := mime.ParseMediaType(exp.header.Get("Content-Disposition"))
	if err != nil || params["filename"] != "Импорт "+w.tag+" — вопросы.zip" {
		t.Errorf("имя файла: %v %v", params, err)
	}

	// Повторный импорт выгрузки без правок: обе строки — «без изменений», загружать нечего
	// (решение 111), вопросы и их дата изменения не тронуты.
	back := w.adm.importUpload(w.form("update", nil), params["filename"], exp.raw)
	expect(t, back, http.StatusCreated, "")
	for _, line := range []int{2, 3} {
		if a, p := rowAction(back, line), rowProblems(back, line); a != "unchanged" || len(p) != 0 {
			t.Errorf("строка %d: %s %v", line, a, p)
		}
	}
	if sum := back.body["summary"].(map[string]any); sum["unchanged"] != float64(2) || sum["update"] != float64(0) {
		t.Errorf("итог: %v", sum)
	}
	expect(t, commit(w.adm, int64(back.body["id"].(float64))), http.StatusUnprocessableEntity, "import_empty")

	// Правка одной строки: она — обновление, вторая — без изменений и не трогается.
	updatedAt := func(text string) string {
		var at string
		if err := w.e.pool.QueryRow(t.Context(), `SELECT updated_at::text FROM questions WHERE topic_id = $1 AND text = $2`, w.topic, text).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	sameBefore := updatedAt("С картинкой")
	edited := editExport(t, exp.raw, "Отключённый", "Баллы", "3")
	back = w.adm.importUpload(w.form("update", nil), params["filename"], edited)
	expect(t, back, http.StatusCreated, "")
	if rowAction(back, 2) != "unchanged" || rowAction(back, 3) != "update" {
		t.Fatalf("действия: %s %s", rowAction(back, 2), rowAction(back, 3))
	}
	done := commit(w.adm, int64(back.body["id"].(float64)))
	expect(t, done, http.StatusOK, "")
	if done.body["updated_count"] != float64(1) || done.body["skipped_count"] != float64(1) {
		t.Errorf("итог загрузки: %v", done.body)
	}
	if got := updatedAt("С картинкой"); got != sameBefore {
		t.Errorf("вопрос без изменений обновлён: %s → %s", sameBefore, got)
	}
	after := w.questions(w.topic)
	if len(after) != len(before) {
		t.Fatalf("вопросов было %d, стало %d", len(before), len(after))
	}
	for _, x := range after {
		q := x.(map[string]any)
		full := w.adm.do(http.MethodGet, "/questions/"+itoa(int64(q["id"].(float64))), nil).body
		switch q["text"] {
		case "С картинкой":
			if full["text_kk"] != "Суретпен" || len(full["images"].([]any)) != 1 || full["is_active"] != true {
				t.Errorf("вопрос с картинкой: %v", full)
			}
		case "Отключённый":
			if full["is_active"] != false || full["weight"] != float64(3) || full["type"] != "multi" {
				t.Errorf("отключённый вопрос после правки: %v", full)
			}
		default:
			t.Errorf("лишний вопрос: %v", q["text"])
		}
	}
	// Решение 112: правку текста возвращают одним .xlsx без ZIP — картинки по выгруженным
	// именам остаются прежними.
	imagesOf := func(text string) []int64 {
		var ids []int64
		if err := w.e.pool.QueryRow(t.Context(), `SELECT coalesce(array_agg(qi.image_id ORDER BY qi.position), '{}') FROM question_images qi
			JOIN questions q ON q.id = qi.question_id WHERE q.topic_id = $1 AND q.text = $2`, w.topic, text).Scan(&ids); err != nil {
			t.Fatal(err)
		}
		return ids
	}
	imgBefore := imagesOf("С картинкой")
	// Выгрузка сделана до правки баллов: повторяем её, чтобы вторая строка совпала с базой.
	book := editBook(t, editBook(t, bookFromZip(t, exp.raw), "Отключённый", "Баллы", "3"), "С картинкой", "Вопрос", "С картинкой, исправлено")
	back = w.adm.importUpload(w.form("update", nil), "вопросы.xlsx", book)
	expect(t, back, http.StatusCreated, "")
	if a, p := rowAction(back, 2), rowProblems(back, 2); a != "update" || len(p) != 0 {
		t.Fatalf("правка текста без ZIP: %s %v", a, p)
	}
	if a := rowAction(back, 3); a != "unchanged" {
		t.Errorf("строка без картинок: %s", a)
	}
	expect(t, commit(w.adm, int64(back.body["id"].(float64))), http.StatusOK, "")
	if got := imagesOf("С картинкой, исправлено"); !slices.Equal(got, imgBefore) || len(got) != 1 {
		t.Errorf("картинки после правки без ZIP: %v, были %v", got, imgBefore)
	}
	// Неизвестный номер или чужой вопрос в имени — по-прежнему ошибка «нет архива».
	var qid int64
	if err := w.e.pool.QueryRow(t.Context(), `SELECT id FROM questions WHERE topic_id = $1 AND text = 'С картинкой, исправлено'`, w.topic).Scan(&qid); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"q" + itoa(qid) + "_2.png", "q" + itoa(qid+1000) + "_1.png", "q" + itoa(qid) + "_1.gif"} {
		bad := editBook(t, editBook(t, bookFromZip(t, exp.raw), "С картинкой", "Картинка", name), "С картинкой", "Вопрос", "С картинкой, исправлено")
		r := w.adm.importUpload(w.form("update", nil), "вопросы.xlsx", bad)
		expect(t, r, http.StatusCreated, "")
		if !slices.Contains(rowProblems(r, 2), "Картинка:images_no_archive") {
			t.Errorf("%s: %v", name, rowProblems(r, 2))
		}
	}

	// Картинка той же темы не задвоилась: совпала по содержимому.
	var images int
	if err := w.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM images WHERE sha256 = (SELECT i.sha256 FROM images i
		JOIN question_images qi ON qi.image_id = i.id JOIN questions q ON q.id = qi.question_id WHERE q.topic_id = $1 LIMIT 1)
		AND owner_client_id IS NULL`, w.topic).Scan(&images); err != nil || images != 1 {
		t.Errorf("картинок с тем же содержимым: %d, %v", images, err)
	}

	// Выгрузка пишется в журнал действий.
	var n int
	if err := w.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = 'topic.export' AND entity_id = $1
		AND diff->>'questions' = '2' AND diff->>'images' = '1'`, w.topic).Scan(&n); err != nil || n != 1 {
		t.Errorf("журнал выгрузки: %d, %v", n, err)
	}

	// Тема без картинок — один .xlsx.
	plain := int64(w.adm.do(http.MethodPost, "/topics", map[string]any{"name": "Без картинок: " + w.tag}).body["id"].(float64))
	x := w.adm.do(http.MethodGet, "/topics/"+itoa(plain)+"/export", nil)
	expect(t, x, http.StatusOK, "")
	_, params, _ = mime.ParseMediaType(x.header.Get("Content-Disposition"))
	if !strings.Contains(x.header.Get("Content-Type"), "spreadsheetml") || !bytes.HasPrefix(x.raw, []byte("PK")) ||
		params["filename"] != "Без картинок_ "+w.tag+" — вопросы.xlsx" {
		t.Errorf("тема без картинок: %s %v", x.header.Get("Content-Type"), params)
	}
}

// editExport меняет в выгрузке значение колонки col у строки с вопросом text.
func editExport(t *testing.T, raw []byte, text, col, value string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.Name, ".xlsx") {
			data = editBook(t, data, text, col, value)
		}
		entries[f.Name] = data
	}
	return zipFile(t, entries)
}

// bookFromZip достаёт книгу из архива выгрузки.
func bookFromZip(t *testing.T, raw []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".xlsx") {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
	}
	t.Fatal("в архиве нет книги")
	return nil
}

func editBook(t *testing.T, data []byte, text, col, value string) []byte {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows("Вопросы")
	if err != nil {
		t.Fatal(err)
	}
	c := slices.Index(rows[0], col)
	for i, r := range rows {
		if len(r) > 0 && r[0] == text {
			cell, _ := excelize.CoordinatesToCellName(c+1, i+1)
			if err := f.SetCellStr("Вопросы", cell, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Тема клиента выгружается только тем, кто видит клиента (FR-OWN-4, FR-ROLE-2).
func TestTopicExportAccess(t *testing.T) {
	w := newImportWorld(t)
	path := "/topics/" + itoa(w.clientTopic) + "/export"
	own := w.e.staff(w.adm, []string{"manager"}, []int64{w.client})
	expect(t, own.do(http.MethodGet, path, nil), http.StatusOK, "")
	// Менеджер без привязок видит всех клиентов, поэтому «чужой» привязан к другому клиенту.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "ex"+w.tag, "Другой "+w.tag)})
	expect(t, other.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	expect(t, w.adm.do(http.MethodGet, "/topics/999999999/export", nil), http.StatusNotFound, "not_found")
	expect(t, w.e.client().do(http.MethodGet, path, nil), http.StatusUnauthorized, "")
}

// Использованный вопрос: та же строка — «без изменений», другая картинка — ошибка уже в
// предпросмотре, а не отказ всей загрузки (FR-Q-7, решение 111).
func TestImportUsedQuestionImages(t *testing.T) {
	w := newImportWorld(t)
	first, second := pngFile(t), pngFile(t)
	upload := func(mode string, change map[string]any, img []byte) resp {
		row := importRow("С картинкой", 1, map[string]any{"Картинка": "a.png"})
		for k, v := range change {
			row[slices.Index(importHeader, any(k))] = v
		}
		r := w.adm.importUpload(w.form(mode, nil), "q.zip", zipFile(t, map[string][]byte{"q.xlsx": xlsxFile(t, row), "images/a.png": img}))
		expect(t, r, http.StatusCreated, "")
		return r
	}
	r := upload("add", nil, first)
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
	id := int64(w.questions(w.topic)[0].(map[string]any)["id"].(float64))
	w.e.useQuestion(t, w.adm, id)

	if r = upload("update", map[string]any{"ID": id}, first); rowAction(r, 2) != "unchanged" {
		t.Errorf("та же строка: %s %v", rowAction(r, 2), rowProblems(r, 2))
	}
	if r = upload("update", map[string]any{"ID": id}, second); !slices.Contains(rowProblems(r, 2), "ID:question_used") {
		t.Errorf("другая картинка у использованного вопроса: %s %v", rowAction(r, 2), rowProblems(r, 2))
	}
}

// «Обновить существующие» (решение 113): в одном файле — вопросы разных владельцев и тем; новая
// картинка сохраняется за владельцем своего вопроса, а невидимый пользователю вопрос — «нет такого».
func TestImportUpdateMixedOwners(t *testing.T) {
	w := newImportWorld(t)
	add := func(form map[string]string, text string) int64 {
		r := w.adm.importUpload(form, "q.xlsx", xlsxFile(t, importRow(text, 1, nil)))
		expect(t, r, http.StatusCreated, "")
		expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
		var id int64
		if err := w.e.pool.QueryRow(t.Context(), `SELECT id FROM questions WHERE text = $1`, text).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	lib := add(w.form("add", nil), "Библиотечный "+w.tag)
	own := add(w.form("add", map[string]string{"owner_client_id": itoa(w.client), "topic_id": itoa(w.clientTopic)}), "Клиентский "+w.tag)

	png := pngFile(t)
	file := zipFile(t, map[string][]byte{
		"q.xlsx": xlsxFile(t,
			importRow("Библиотечный, правка", 1, map[string]any{"ID": lib}),
			importRow("Клиентский, правка", 1, map[string]any{"ID": own, "Картинка": "новая.png"}),
		),
		"images/новая.png": png,
	})
	r := w.adm.importUpload(w.form("update", nil), "q.zip", file)
	expect(t, r, http.StatusCreated, "")
	if rowAction(r, 2) != "update" || rowAction(r, 3) != "update" || len(rowProblems(r, 2))+len(rowProblems(r, 3)) != 0 {
		t.Fatalf("строки: %s %v; %s %v", rowAction(r, 2), rowProblems(r, 2), rowAction(r, 3), rowProblems(r, 3))
	}
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
	var owner *int64
	var topic int64
	if err := w.e.pool.QueryRow(t.Context(), `SELECT i.owner_client_id, q.topic_id FROM question_images qi
		JOIN images i ON i.id = qi.image_id JOIN questions q ON q.id = qi.question_id WHERE qi.question_id = $1`, own).Scan(&owner, &topic); err != nil {
		t.Fatal(err)
	}
	if owner == nil || *owner != w.client || topic != w.clientTopic {
		t.Errorf("картинка клиента: владелец %v, тема %d", owner, topic)
	}

	// Менеджер другого клиента: клиентский вопрос для него не существует.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "um"+w.tag, "Другой "+w.tag)})
	r = other.importUpload(w.form("update", nil), "q.xlsx", xlsxFile(t,
		importRow("Библиотечный", 1, map[string]any{"ID": lib}),
		importRow("Клиентский", 1, map[string]any{"ID": own}),
	))
	expect(t, r, http.StatusCreated, "")
	if rowAction(r, 2) != "update" || !slices.Equal(rowProblems(r, 3), []string{"ID:id_not_found"}) {
		t.Errorf("менеджер другого клиента: %s; %v", rowAction(r, 2), rowProblems(r, 3))
	}
}
