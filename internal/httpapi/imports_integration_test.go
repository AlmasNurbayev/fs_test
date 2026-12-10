//go:build integration

package httpapi

import (
	"archive/zip"
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// Импорт вопросов (FR-IMP-1…8, разд. 5): предпросмотр, сверка со справочниками, сохранение.

var importHeader = []any{"ID", "Вопрос", "Вопрос (каз)", "Тип", "Ответ 1", "Ответ 2", "Ответ 3",
	"Ответ 1 (каз)", "Ответ 2 (каз)", "Ответ 3 (каз)", "Правильные", "Баллы", "Сложность", "Картинка", "Пояснение", "Пояснение (каз)", "Активен"}

// importRow — строка с вопросом на русском и тремя вариантами; change правит ячейки по названию колонки.
func importRow(text string, correct any, change map[string]any) []any {
	vals := map[string]any{"Вопрос": text, "Ответ 1": "Один", "Ответ 2": "Два", "Ответ 3": "Три", "Правильные": correct}
	for k, v := range change {
		vals[k] = v
	}
	row := make([]any, len(importHeader))
	for i, h := range importHeader {
		row[i] = vals[h.(string)]
	}
	return row
}

func xlsxFile(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	return xlsxWithHeader(t, importHeader, rows...)
}

func xlsxWithHeader(t *testing.T, header []any, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	if _, err := f.NewSheet("Вопросы"); err != nil {
		t.Fatal(err)
	}
	_ = f.DeleteSheet("Sheet1")
	for i, row := range append([][]any{header}, rows...) {
		for j, v := range row {
			if v == nil {
				continue
			}
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			if err := f.SetCellValue("Вопросы", cell, v); err != nil {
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

func zipFile(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// importUpload отправляет форму: поля, затем файл последним.
func (c *client) importUpload(fields map[string]string, name string, data []byte) resp {
	c.e.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, k := range []string{"mode", "owner_client_id", "topic_id", "software_id", "version_from_id", "version_to_id"} {
		if v, ok := fields[k]; ok {
			_ = w.WriteField(k, v)
		}
	}
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		c.e.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return c.send(http.MethodPost, "/imports", b.Bytes(), "Content-Type", w.FormDataContentType())
}

// problems — проблемы строки как «колонка:код».
func rowProblems(r resp, line int) []string {
	var out []string
	for _, x := range r.body["rows"].([]any) {
		row := x.(map[string]any)
		if int(row["line"].(float64)) != line {
			continue
		}
		for _, p := range row["problems"].([]any) {
			pm := p.(map[string]any)
			out = append(out, pm["column"].(string)+":"+pm["code"].(string))
		}
	}
	return out
}

func rowAction(r resp, line int) string {
	for _, x := range r.body["rows"].([]any) {
		if row := x.(map[string]any); int(row["line"].(float64)) == line {
			return row["action"].(string)
		}
	}
	return ""
}

type importWorld struct {
	e              *env
	adm            *client
	tag            string
	client, topic  int64
	clientTopic    int64
	software       int64
	v31, v32, v310 int64
}

func newImportWorld(t *testing.T) *importWorld {
	t.Helper()
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	w := &importWorld{e: e, adm: adm, tag: unique()}
	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	w.client = newClient(t, adm, "im"+w.tag, "Клиент импорта "+w.tag)
	w.topic = id(adm.do(http.MethodPost, "/topics", map[string]any{"name": "Импорт " + w.tag}))
	w.clientTopic = id(adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": w.client, "name": "Клиентская " + w.tag}))
	w.software = id(adm.do(http.MethodPost, "/software", map[string]any{"name": "ПО импорта " + w.tag, "short_name": "ПИ" + w.tag}))
	version := func(minor, release int) int64 {
		return id(adm.do(http.MethodPost, "/software/"+itoa(w.software)+"/versions", map[string]any{"major": 3, "minor": minor, "release": release}))
	}
	w.v31, w.v32, w.v310 = version(1, 0), version(2, 0), version(10, 0)
	return w
}

// form — поля формы загрузки. У «обновить существующие» полей, кроме режима, нет (решение 113).
func (w *importWorld) form(mode string, change map[string]string) map[string]string {
	if mode == "update" {
		return map[string]string{"mode": mode}
	}
	f := map[string]string{"mode": mode, "topic_id": itoa(w.topic), "software_id": itoa(w.software), "version_from_id": itoa(w.v31)}
	for k, v := range change {
		if v == "" {
			delete(f, k)
		} else {
			f[k] = v
		}
	}
	return f
}

func (w *importWorld) questions(topic int64) []any {
	r := w.adm.do(http.MethodGet, fmt.Sprintf("/questions?topic_id=%d&limit=200", topic), nil)
	expect(w.e.t, r, http.StatusOK, "")
	return r.body["items"].([]any)
}

func commit(c *client, id int64, excluded ...int) resp {
	if excluded == nil {
		excluded = []int{}
	}
	return c.do(http.MethodPost, fmt.Sprintf("/imports/%d/commit", id), map[string]any{"excluded_rows": excluded})
}

// FR-IMP-3, FR-IMP-4, FR-IMP-6: предпросмотр с ошибками по строкам и колонкам, исключение
// строк, сохранение одной транзакцией, повторное сохранение отклоняется.
func TestImportFlow(t *testing.T) {
	w := newImportWorld(t)
	data := xlsxFile(t,
		importRow("Первый вопрос", 1, map[string]any{"Баллы": "2,5"}),
		importRow("Второй вопрос", "1;3", nil),
		importRow("Без правильного", "", nil),
	)
	r := w.adm.importUpload(w.form("add", nil), "вопросы.xlsx", data)
	expect(t, r, http.StatusCreated, "")
	imp := int64(r.body["id"].(float64))
	sum := r.body["summary"].(map[string]any)
	if r.body["status"] != "preview" || sum["create"] != float64(2) || sum["errors"] != float64(1) || sum["skip"] != float64(0) ||
		r.body["file_name"] != "вопросы.xlsx" || r.body["topic_id"] != float64(w.topic) {
		t.Fatalf("предпросмотр: %v", r.body)
	}
	if got := rowProblems(r, 4); !slices.Equal(got, []string{"Правильные:no_correct"}) {
		t.Errorf("строка 4: %v", got)
	}
	if len(w.questions(w.topic)) != 0 {
		t.Fatal("предпросмотр ничего не сохраняет")
	}

	// Те же данные по GET, пока не загружено.
	again := w.adm.do(http.MethodGet, "/imports/"+itoa(imp), nil)
	expect(t, again, http.StatusOK, "")
	if again.body["summary"].(map[string]any)["create"] != float64(2) || len(again.body["rows"].([]any)) != 3 {
		t.Fatalf("GET: %v", again.body)
	}

	// Ошибки не исключены — отказ, ничего не сохранено.
	r = commit(w.adm, imp)
	expect(t, r, http.StatusConflict, "import_has_errors")
	if len(w.questions(w.topic)) != 0 {
		t.Fatal("отказ не должен ничего сохранять")
	}
	// Исключили строки с ошибками.
	expect(t, commit(w.adm, imp, 999), http.StatusUnprocessableEntity, "validation_failed")
	r = commit(w.adm, imp, 4)
	expect(t, r, http.StatusOK, "")
	if r.body["status"] != "committed" || r.body["created_count"] != float64(2) || r.body["skipped_count"] != float64(1) || r.body["error_count"] != float64(1) {
		t.Fatalf("итог: %v", r.body)
	}
	items := w.questions(w.topic)
	if len(items) != 2 {
		t.Fatalf("вопросов %d", len(items))
	}
	first := w.adm.do(http.MethodGet, "/questions/"+itoa(int64(items[len(items)-1].(map[string]any)["id"].(float64))), nil)
	expect(t, first, http.StatusOK, "")
	var found bool
	for _, x := range items {
		q := w.adm.do(http.MethodGet, "/questions/"+itoa(int64(x.(map[string]any)["id"].(float64))), nil)
		if q.body["text"] == "Первый вопрос" {
			found = true
			if q.body["weight"] != float64(2.5) || q.body["version_from"] != "3.1" || q.body["software_id"] != float64(w.software) ||
				q.body["type"] != "single" || q.body["owner_client_id"] != nil {
				t.Errorf("первый вопрос: %v", q.body)
			}
		}
		if q.body["text"] == "Второй вопрос" && (q.body["type"] != "multi" || q.body["version_from"] != "3.1") {
			t.Errorf("второй вопрос: %v", q.body)
		}
	}
	if !found {
		t.Error("вопрос не создан")
	}
	var n int
	if err := w.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM questions WHERE import_id = $1`, imp).Scan(&n); err != nil || n != 2 {
		t.Errorf("import_id у вопросов: %d %v", n, err)
	}

	// Повторно — нельзя; журнал показывает импорт.
	expect(t, commit(w.adm, imp), http.StatusConflict, "import_not_pending")
	expect(t, w.adm.do(http.MethodDelete, "/imports/"+itoa(imp), nil), http.StatusConflict, "import_not_pending")
	list := w.adm.do(http.MethodGet, "/imports", nil)
	expect(t, list, http.StatusOK, "")
	if list.body["items"].([]any)[0].(map[string]any)["id"] != float64(imp) {
		t.Errorf("журнал: %v", list.body)
	}
	done := w.adm.do(http.MethodGet, "/imports/"+itoa(imp), nil)
	expect(t, done, http.StatusOK, "")
	if len(done.body["rows"].([]any)) != 0 || done.body["summary"].(map[string]any)["create"] != float64(2) {
		t.Errorf("загруженный импорт: %v", done.body)
	}
}

// FR-IMP-1, FR-OWN-1: вопросы становятся материалом клиента, тема должна быть клиента.
func TestImportOwner(t *testing.T) {
	w := newImportWorld(t)
	data := xlsxFile(t, importRow("Клиентский", 1, nil))
	f := w.form("add", map[string]string{"topic_id": itoa(w.clientTopic), "software_id": "", "version_from_id": "", "owner_client_id": itoa(w.client)})
	r := w.adm.importUpload(f, "q.xlsx", data)
	expect(t, r, http.StatusCreated, "")
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
	items := w.questions(w.clientTopic)
	if len(items) != 1 || items[0].(map[string]any)["owner_client_id"] != float64(w.client) {
		t.Fatalf("материал клиента: %v", items)
	}
	// Тема библиотеки при владельце-клиенте и наоборот.
	r = w.adm.importUpload(w.form("add", map[string]string{"owner_client_id": itoa(w.client)}), "q.xlsx", data)
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	r = w.adm.importUpload(w.form("add", map[string]string{"topic_id": itoa(w.clientTopic)}), "q.xlsx", data)
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	// Версия без ПО и неверный режим.
	expect(t, w.adm.importUpload(w.form("add", map[string]string{"software_id": ""}), "q.xlsx", data), http.StatusUnprocessableEntity, "validation_failed")
	// Клиент в архиве (FR-ARC-1).
	expect(t, w.adm.do(http.MethodPut, "/clients/"+itoa(w.client), map[string]any{"code": "im" + w.tag, "name": "Клиент импорта " + w.tag, "is_active": false}), http.StatusOK, "")
	f["owner_client_id"] = itoa(w.client)
	expect(t, w.adm.importUpload(f, "q.xlsx", data), http.StatusConflict, "client_archived")
}

// FR-IMP-5, FR-IMP-4, FR-Q-7: режимы «добавить новые» и «обновить существующие» (решение 113), ID чужой темы,
// использованный вопрос.
func TestImportModes(t *testing.T) {
	w := newImportWorld(t)
	first := w.adm.importUpload(w.form("add", nil), "q.xlsx", xlsxFile(t, importRow("Старый текст", 1, nil), importRow("Второй", 2, nil)))
	expect(t, first, http.StatusCreated, "")
	expect(t, commit(w.adm, int64(first.body["id"].(float64))), http.StatusOK, "")
	items := w.questions(w.topic)
	if len(items) != 2 {
		t.Fatalf("вопросов %d", len(items))
	}
	idOf := func(text string) int64 {
		for _, x := range items {
			if m := x.(map[string]any); strings.HasPrefix(m["text"].(string), text) {
				return int64(m["id"].(float64))
			}
		}
		t.Fatalf("нет вопроса %q", text)
		return 0
	}
	oldID, secondID := idOf("Старый"), idOf("Второй")
	other := int64(w.adm.do(http.MethodPost, "/topics", map[string]any{"name": "Другая " + w.tag}).body["id"].(float64))
	foreign := int64(w.adm.do(http.MethodPost, "/questions", map[string]any{"topic_id": other, "type": "single", "text": "Чужой",
		"options": []map[string]any{{"text": "А", "is_correct": true}, {"text": "Б", "is_correct": false}}, "image_ids": []int64{}}).body["id"].(float64))
	used := w.e.useQuestion(t, w.adm, secondID)
	_ = used

	data := xlsxFile(t,
		importRow("Новый текст", 2, map[string]any{"ID": oldID}),
		importRow("Новый вопрос", 1, nil),
		importRow("Чужая тема", 1, map[string]any{"ID": foreign}),
		importRow("Нет такого", 1, map[string]any{"ID": 999999999}),
		importRow("Правка использованного", 1, map[string]any{"ID": secondID}),
	)
	// «Добавить новые»: строки с ID пропускаются.
	r := w.adm.importUpload(w.form("add", nil), "q.xlsx", data)
	expect(t, r, http.StatusCreated, "")
	sum := r.body["summary"].(map[string]any)
	if sum["create"] != float64(1) || sum["skip"] != float64(4) || sum["update"] != float64(0) || rowAction(r, 2) != "skip" {
		t.Fatalf("режим add: %v", r.body["summary"])
	}
	if got := rowProblems(r, 2); !slices.Equal(got, []string{"ID:id_skipped"}) {
		t.Errorf("пропуск: %v", got)
	}
	expect(t, w.adm.do(http.MethodDelete, "/imports/"+itoa(int64(r.body["id"].(float64))), nil), http.StatusNoContent, "")

	// «Обновить существующие» (решение 113): строки по ID, без формы; вопрос другой темы и без ПО
	// обновляется в своей теме, строка без ID пропускается.
	r = w.adm.importUpload(w.form("update", nil), "q.xlsx", data)
	expect(t, r, http.StatusCreated, "")
	sum = r.body["summary"].(map[string]any)
	if sum["create"] != float64(0) || sum["update"] != float64(2) || sum["skip"] != float64(1) || sum["errors"] != float64(2) {
		t.Fatalf("режим update: %v", r.body["summary"])
	}
	if r.body["topic_id"] != nil || r.body["owner_client_id"] != nil || r.body["mode"] != "update" {
		t.Errorf("запись импорта: %v", r.body)
	}
	for line, want := range map[int][]string{3: {"ID:id_missing"}, 4: nil, 5: {"ID:id_not_found"}, 6: {"ID:question_used"}} {
		if got := rowProblems(r, line); !slices.Equal(got, want) {
			t.Errorf("строка %d: %v, ждали %v", line, got, want)
		}
	}
	imp := int64(r.body["id"].(float64))
	expect(t, commit(w.adm, imp), http.StatusConflict, "import_has_errors")
	r = commit(w.adm, imp, 5, 6)
	expect(t, r, http.StatusOK, "")
	if r.body["created_count"] != float64(0) || r.body["updated_count"] != float64(2) {
		t.Fatalf("итог: %v", r.body)
	}
	if q := w.adm.do(http.MethodGet, "/questions/"+itoa(foreign), nil).body; q["text"] != "Чужая тема" || q["topic_id"] != float64(other) || q["software_id"] != nil {
		t.Errorf("вопрос другой темы: тема и ПО должны остаться прежними: %v", q)
	}
	// Параметры формы у обновления не принимаются.
	bad := w.adm.importUpload(map[string]string{"mode": "update", "topic_id": itoa(w.topic)}, "q.xlsx", data)
	expect(t, bad, http.StatusUnprocessableEntity, "validation_failed")
	q := w.adm.do(http.MethodGet, "/questions/"+itoa(oldID), nil)
	if q.body["text"] != "Новый текст" {
		t.Errorf("обновление: %v", q.body)
	}
	// Использованный вопрос не тронут.
	if q := w.adm.do(http.MethodGet, "/questions/"+itoa(secondID), nil); q.body["text"] != "Второй" {
		t.Errorf("использованный изменён: %v", q.body["text"])
	}
}

// FR-IMG-8, FR-IMP-4: картинки из ZIP, повтор файла не плодит картинки, ошибки по именам.
func TestImportArchive(t *testing.T) {
	w := newImportWorld(t)
	png := pngFile(t)
	z := zipFile(t, map[string][]byte{
		"вопросы.xlsx": xlsxFile(t,
			importRow("С картинкой", 1, map[string]any{"Картинка": "Схема.PNG; copy.png"}),
			importRow("Без файла", 1, map[string]any{"Картинка": "нет.png"}),
			importRow("Не картинка", 1, map[string]any{"Картинка": "text.png"}),
		),
		"images/схема.png": png,
		"images/copy.png":  png, // тот же файл под другим именем
		"images/text.png":  []byte("это не картинка"),
	})
	r := w.adm.importUpload(w.form("add", nil), "вопросы.zip", z)
	expect(t, r, http.StatusCreated, "")
	if got := rowProblems(r, 3); !slices.Equal(got, []string{"Картинка:image_missing"}) {
		t.Errorf("строка 3: %v", got)
	}
	if got := rowProblems(r, 4); !slices.Equal(got, []string{"Картинка:image_not_image"}) {
		t.Errorf("строка 4: %v", got)
	}
	r = commit(w.adm, int64(r.body["id"].(float64)), 3, 4)
	expect(t, r, http.StatusOK, "")
	items := w.questions(w.topic)
	if len(items) != 1 {
		t.Fatalf("вопросов %d", len(items))
	}
	q := w.adm.do(http.MethodGet, "/questions/"+itoa(int64(items[0].(map[string]any)["id"].(float64))), nil)
	imgs := q.body["images"].([]any)
	if len(imgs) != 1 && len(imgs) != 2 {
		t.Fatalf("картинки: %v", q.body["images"])
	}
	var n int
	if err := w.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM images WHERE owner_client_id IS NULL AND sha256 = sha256($1)`, png).Scan(&n); err != nil || n != 1 {
		t.Errorf("одинаковые файлы хранятся один раз: %d %v", n, err)
	}
}

// Разд. 6.2 требований: файл не годится целиком — ошибка с причиной, ничего не сохраняется.
func TestImportBadFiles(t *testing.T) {
	w := newImportWorld(t)
	book := xlsxFile(t, importRow("В", 1, nil))
	cases := []struct {
		name, code string
		data       []byte
	}{
		{"не таблица", "not_spreadsheet", []byte("просто текст")},
		{"обход каталога", "zip_unsafe_path", zipFile(t, map[string][]byte{"q.xlsx": book, "images/../../x.png": []byte("x")})},
		{"нет книги", "zip_no_xlsx", zipFile(t, map[string][]byte{"images/a.png": pngFile(t)})},
		{"без нужных колонок", "missing_column", xlsxFileWithHeader(t, []any{"Что-то", "Другое"}, []any{"а", "б"})},
	}
	for _, c := range cases {
		r := w.adm.importUpload(w.form("add", nil), "f.xlsx", c.data)
		expect(t, r, http.StatusUnprocessableEntity, "import_file_invalid")
		if got := r.body["details"].(map[string]any)["code"]; got != c.code {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	// Поля после файла и неизвестные поля не принимаются.
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	part, _ := mw.CreateFormFile("file", "q.xlsx")
	_, _ = part.Write(book)
	for k, v := range w.form("add", nil) {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	expect(t, w.adm.send(http.MethodPost, "/imports", b.Bytes(), "Content-Type", mw.FormDataContentType()), http.StatusUnprocessableEntity, "validation_failed")
}

func xlsxFileWithHeader(t *testing.T, header []any, rows ...[]any) []byte {
	t.Helper()
	old := importHeader
	importHeader = header
	defer func() { importHeader = old }()
	return xlsxFile(t, rows...)
}

// FR-ROLE-2: чужой импорт для менеджера не существует; шаблон доступен тем, кто ведёт банк.
func TestImportAccess(t *testing.T) {
	w := newImportWorld(t)
	mgr := w.e.staff(w.adm, []string{"manager"}, []int64{w.client})
	r := w.adm.importUpload(w.form("add", nil), "q.xlsx", xlsxFile(t, importRow("В", 1, nil)))
	expect(t, r, http.StatusCreated, "")
	imp := int64(r.body["id"].(float64))
	expect(t, mgr.do(http.MethodGet, "/imports/"+itoa(imp), nil), http.StatusNotFound, "not_found")
	expect(t, commit(mgr, imp), http.StatusNotFound, "not_found")
	if list := mgr.do(http.MethodGet, "/imports", nil); list.status == http.StatusOK && list.body["total"] != float64(0) {
		t.Errorf("менеджер видит чужие импорты: %v", list.body)
	}
	// Менеджер не заводит материал библиотеки чужого клиента: тема другого клиента ему не видна.
	otherClient := newClient(t, w.adm, "oc"+w.tag, "Другой "+w.tag)
	otherTopic := int64(w.adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": otherClient, "name": "Чужая " + w.tag}).body["id"].(float64))
	f := w.form("add", map[string]string{"topic_id": itoa(otherTopic), "owner_client_id": itoa(otherClient)})
	if r := mgr.importUpload(f, "q.xlsx", xlsxFile(t, importRow("В", 1, nil))); r.status != http.StatusNotFound && r.status != http.StatusUnprocessableEntity {
		t.Errorf("чужой клиент: %d", r.status)
	}
	// Шаблон.
	tpl := mgr.do(http.MethodGet, "/imports/template", nil)
	if tpl.status != http.StatusOK || !strings.Contains(tpl.header.Get("Content-Type"), "spreadsheetml") || !bytes.HasPrefix(tpl.raw, []byte("PK")) {
		t.Errorf("шаблон: %d %s", tpl.status, tpl.header.Get("Content-Type"))
	}
	// Тестируемый ничего этого не видит.
	expect(t, w.e.client().do(http.MethodGet, "/imports", nil), http.StatusUnauthorized, "")
}

// Между предпросмотром и сохранением справочники могли измениться: проверки идут заново.
func TestImportChangedAfterPreview(t *testing.T) {
	w := newImportWorld(t)
	r := w.adm.importUpload(w.form("add", nil), "q.xlsx", xlsxFile(t, importRow("В", 1, nil)))
	expect(t, r, http.StatusCreated, "")
	imp := int64(r.body["id"].(float64))
	expect(t, w.adm.do(http.MethodPut, "/topics/"+itoa(w.topic), map[string]any{"parent_id": nil, "name": "Импорт " + w.tag, "is_active": false}), http.StatusOK, "")
	expect(t, commit(w.adm, imp), http.StatusConflict, "topic_archived")
	if len(w.questions(w.topic)) != 0 {
		t.Error("после отказа ничего не сохранено")
	}
}

// NFR-P-4: импорт 1000 вопросов с картинками — до 30 секунд (предпросмотр и сохранение вместе).
func TestImportThroughput(t *testing.T) {
	if testing.Short() {
		t.Skip("замер времени пропускается с -short")
	}
	w := newImportWorld(t)
	const questions, pictures = 1000, 200
	entries := map[string][]byte{}
	for i := range pictures {
		entries[fmt.Sprintf("images/p%03d.png", i)] = pngFile(t)
	}
	rows := make([][]any, 0, questions)
	for i := range questions {
		rows = append(rows, importRow(fmt.Sprintf("Вопрос %d про отпуск", i), 1, map[string]any{"Картинка": fmt.Sprintf("p%03d.png", i%pictures)}))
	}
	entries["вопросы.xlsx"] = xlsxFile(t, rows...)
	z := zipFile(t, entries)

	start := time.Now()
	r := w.adm.importUpload(w.form("add", nil), "большой.zip", z)
	expect(t, r, http.StatusCreated, "")
	preview := time.Since(start)
	if r.body["summary"].(map[string]any)["create"] != float64(questions) {
		t.Fatalf("предпросмотр: %v", r.body["summary"])
	}
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
	total := time.Since(start)
	t.Logf("%d вопросов, %d картинок, архив %d КБ: предпросмотр %v, всего %v", questions, pictures, len(z)/1024, preview.Round(time.Millisecond), total.Round(time.Millisecond))
	if total > 30*time.Second {
		t.Errorf("импорт занял %v, норма NFR-P-4 — 30 с", total)
	}
	var n int
	if err := w.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM questions WHERE topic_id = $1`, w.topic).Scan(&n); err != nil || n != questions {
		t.Errorf("создано %d вопросов: %v", n, err)
	}
}

// Два «Загрузить» одновременно: сохраняется один раз (FR-IMP-6).
func TestImportConcurrentCommit(t *testing.T) {
	w := newImportWorld(t)
	r := w.adm.importUpload(w.form("add", nil), "q.xlsx", xlsxFile(t, importRow("Один", 1, nil), importRow("Два", 1, nil)))
	expect(t, r, http.StatusCreated, "")
	imp := int64(r.body["id"].(float64))
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { statuses <- commit(w.adm, imp).status })
	}
	wg.Wait()
	close(statuses)
	var got []int
	for s := range statuses {
		got = append(got, s)
	}
	slices.Sort(got)
	if !slices.Equal(got, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("ответы %v", got)
	}
	if n := len(w.questions(w.topic)); n != 2 {
		t.Fatalf("создано %d вопросов", n)
	}
}

// Решение 104: версии ПО задаются только формой. Колонки «Версия с» и «Версия по» из старых
// файлов не распознаются: предупреждение, значение не используется.
func TestImportVersionsOnlyFromForm(t *testing.T) {
	w := newImportWorld(t)
	data := xlsxWithHeader(t, append(slices.Clone(importHeader), "Версия с", "Версия по"),
		append(importRow("Из старого файла", 1, nil), "3.2", "3.10"))
	r := w.adm.importUpload(w.form("add", nil), "старый.xlsx", data)
	expect(t, r, http.StatusCreated, "")
	problems := r.body["file_problems"].([]any)
	if len(problems) != 2 || problems[0].(map[string]any)["code"] != "unknown_column" || problems[0].(map[string]any)["warning"] != true {
		t.Fatalf("проблемы файла: %v", problems)
	}
	expect(t, commit(w.adm, int64(r.body["id"].(float64))), http.StatusOK, "")
	q := w.adm.do(http.MethodGet, "/questions/"+itoa(int64(w.questions(w.topic)[0].(map[string]any)["id"].(float64))), nil)
	if q.body["version_from"] != "3.1" || q.body["version_to"] != nil {
		t.Errorf("версии должны быть из формы: %v", q.body)
	}
}

// Журнал хранит только загруженные импорты (FR-IMP-7): неудачная загрузка, отменённый и
// забытый предпросмотр записей не оставляют.
func TestImportFailedAttemptsNotStored(t *testing.T) {
	w := newImportWorld(t)
	journal := func() int {
		r := w.adm.do(http.MethodGet, "/imports?limit=200", nil)
		expect(t, r, http.StatusOK, "")
		return int(r.body["total"].(float64))
	}
	before := journal()

	// Файл не годится целиком.
	expect(t, w.adm.importUpload(w.form("add", nil), "q.xlsx", []byte("не книга")), http.StatusUnprocessableEntity, "import_file_invalid")
	if journal() != before {
		t.Error("отклонённый файл попал в журнал")
	}

	// Отмена предпросмотра.
	good := xlsxFile(t, importRow("Вопрос", 1, nil))
	r := w.adm.importUpload(w.form("add", nil), "q.xlsx", good)
	expect(t, r, http.StatusCreated, "")
	id := int64(r.body["id"].(float64))
	if journal() != before+1 {
		t.Fatal("предпросмотр должен быть виден до подтверждения")
	}
	expect(t, w.adm.do(http.MethodDelete, "/imports/"+itoa(id), nil), http.StatusNoContent, "")
	expect(t, w.adm.do(http.MethodGet, "/imports/"+itoa(id), nil), http.StatusNotFound, "not_found")
	if journal() != before {
		t.Error("отменённый предпросмотр остался в журнале")
	}

	// Забытый предпросмотр исчезает при следующей загрузке.
	r = w.adm.importUpload(w.form("add", nil), "q.xlsx", good)
	expect(t, r, http.StatusCreated, "")
	old := int64(r.body["id"].(float64))
	if _, err := w.e.pool.Exec(t.Context(), `UPDATE imports SET created_at = now() - interval '2 days' WHERE id = $1`, old); err != nil {
		t.Fatal(err)
	}
	r = w.adm.importUpload(w.form("add", nil), "q.xlsx", good)
	expect(t, r, http.StatusCreated, "")
	expect(t, w.adm.do(http.MethodGet, "/imports/"+itoa(old), nil), http.StatusNotFound, "not_found")
	if journal() != before+1 {
		t.Errorf("в журнале %d записей, ожидалась одна новая", journal())
	}
}

// Решение 107: файл загруженного импорта не хранится, а журнал помнит, кто и что загрузил.
func TestImportFileRemovedAfterCommit(t *testing.T) {
	w := newImportWorld(t)
	r := w.adm.importUpload(w.form("add", nil), "вопросы.xlsx", xlsxFile(t, importRow("Один", 1, nil)))
	expect(t, r, http.StatusCreated, "")
	id := int64(r.body["id"].(float64))
	files := func() int {
		list, err := os.ReadDir(filepath.Join(w.e.importDir, "imports"))
		if err != nil {
			return 0
		}
		return len(list)
	}
	if files() != 1 {
		t.Fatalf("до подтверждения файл должен лежать на диске, файлов %d", files())
	}
	expect(t, commit(w.adm, id), http.StatusOK, "")
	if n := files(); n != 0 {
		t.Errorf("после загрузки на диске осталось файлов: %d", n)
	}
	var path *string
	if err := w.e.pool.QueryRow(t.Context(), `SELECT file_path FROM imports WHERE id = $1`, id).Scan(&path); err != nil || path != nil {
		t.Errorf("file_path = %v, %v", path, err)
	}
	got := w.adm.do(http.MethodGet, "/imports/"+itoa(id), nil)
	expect(t, got, http.StatusOK, "")
	if got.body["file_name"] != "вопросы.xlsx" || got.body["uploaded_by_name"] == "" || got.body["created_count"] != float64(1) || got.body["status"] != "committed" {
		t.Errorf("журнал: %v", got.body)
	}
}
