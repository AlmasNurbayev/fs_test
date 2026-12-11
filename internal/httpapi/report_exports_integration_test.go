//go:build integration

package httpapi

import (
	"bytes"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// openXLSX — книга из ответа выгрузки.
func openXLSX(t *testing.T, r resp) *excelize.File {
	t.Helper()
	if !strings.Contains(r.header.Get("Content-Type"), "spreadsheetml") || !bytes.HasPrefix(r.raw, []byte("PK")) {
		t.Fatalf("не XLSX: %v", r.header)
	}
	f, err := excelize.OpenReader(bytes.NewReader(r.raw))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// findRow — первая строка листа, где в колонке col стоит value.
func findRow(t *testing.T, f *excelize.File, sheet string, col int, value string) []string {
	t.Helper()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if col < len(r) && r[col] == value {
			return r
		}
	}
	t.Fatalf("на листе %q нет строки с %q в колонке %d", sheet, value, col)
	return nil
}

func expectPDF(t *testing.T, r resp, name string) {
	t.Helper()
	expect(t, r, http.StatusOK, "")
	if r.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.raw, []byte("%PDF-")) ||
		r.header.Get("Cache-Control") != "no-store" || !strings.Contains(r.header.Get("Content-Disposition"), "filename*=utf-8''") {
		t.Fatalf("%s: не PDF: %v", name, r.header)
	}
}

// TestReportExports — выгрузки отчётов о сотруднике (FR-RE-1, FR-RE-3, FR-RA-3, часть 6.3б).
func TestReportExports(t *testing.T) {
	w := newAttemptWorld(t, 2)
	p0, p1 := w.people[0], w.people[1]
	test := w.test("Выгрузка "+w.tag, "summary")
	a0, _ := w.assign(test, "password", p0)
	a1, _ := w.assign(test, "password", p1)
	c0, c1 := w.login(p0), w.login(p1)
	failed := passAttempt(t, c0, a0, false, false)
	passed := passAttempt(t, c1, a1, true, false)
	me := w.adm.do(http.MethodGet, "/me", nil).body
	adminID, adminLogin := int64(me["id"].(float64)), me["login"].(string)
	w.exec(`UPDATE attempts SET annulled_at = now(), annulled_by = $2, annul_reason = 'Списывал' WHERE id = $1`, failed, adminID)
	// Markdown в тексте вопроса: в PDF — оформлением, в XLSX — текстом без разметки.
	w.exec(`UPDATE questions SET text = '**Жирный** вопрос #set page(width: 1pt)' WHERE id = ANY($1)`, w.questions)

	// Персональный отчёт: PDF и XLSX.
	personal := "/reports/examinees/" + itoa(p0.id) + "/export?format="
	expectPDF(t, w.adm.do(http.MethodGet, personal+"pdf", nil), "персональный PDF")
	r := w.adm.do(http.MethodGet, personal+"xlsx", nil)
	expect(t, r, http.StatusOK, "")
	f := openXLSX(t, r)
	if props, err := f.GetDocProps(); err != nil || props.Creator != adminLogin || !strings.Contains(props.Description, adminLogin) {
		t.Errorf("свойства файла (FR-RE-3): %+v, %v", props, err)
	}
	if hf, err := f.GetHeaderFooter("Персональный отчёт"); err != nil || hf == nil || !strings.Contains(hf.OddFooter, adminLogin) {
		t.Errorf("колонтитул: %+v, %v", hf, err)
	}
	row := findRow(t, f, "Персональный отчёт", 0, "Выгрузка "+w.tag)
	if len(row) < 14 || row[12] != "Не сдал" || !strings.Contains(row[13], "Причина: Списывал") {
		t.Errorf("строка аннулированной попытки: %q", row)
	}

	// Детализация: по умолчанию без правильных ответов (решение 125) — файл можно пересылать.
	attempt := "/attempts/" + itoa(passed) + "/export?format="
	expectPDF(t, w.adm.do(http.MethodGet, attempt+"pdf", nil), "попытка PDF")
	expectPDF(t, w.adm.do(http.MethodGet, "/attempts/"+itoa(failed)+"/export?format=pdf", nil), "аннулированная попытка PDF")
	r = w.adm.do(http.MethodGet, attempt+"xlsx", nil)
	expect(t, r, http.StatusOK, "")
	f = openXLSX(t, r)
	head := findRow(t, f, "Попытка", 0, "№")
	if slices.Contains(head, "Пояснение") || slices.Contains(head, "Баллы") {
		t.Errorf("пояснения или баллы за вопрос без answers: %q", head)
	}
	q := findRow(t, f, "Попытка", 0, "1")
	if q[2] != "Жирный вопрос #set page(width: 1pt)" || !strings.Contains(q[3], "выбран") || strings.Contains(q[3], "правильный") {
		t.Errorf("вопрос в XLSX без ответов: %q", q)
	}
	if rows := sheetRows(t, f, "Попытка"); strings.Contains(strings.Join(rows[1], ""), "правильные ответы") {
		t.Errorf("метка без ответов: %q", rows[1])
	}
	// С answers=true — правильные варианты, пояснения и красная метка на листе и в колонтитуле.
	r = w.adm.do(http.MethodGet, attempt+"xlsx&answers=true", nil)
	expect(t, r, http.StatusOK, "")
	f = openXLSX(t, r)
	if head := findRow(t, f, "Попытка", 0, "№"); head[len(head)-1] != "Пояснение" || !slices.Contains(head, "Баллы") {
		t.Errorf("заголовки с ответами: %q", head)
	}
	if q := findRow(t, f, "Попытка", 0, "1"); !strings.Contains(q[3], "выбран, правильный") {
		t.Errorf("вопрос в XLSX с ответами: %q", q)
	}
	findRow(t, f, "Попытка", 0, "Содержит правильные ответы — не пересылать")
	if hf, _ := f.GetHeaderFooter("Попытка"); hf == nil || !strings.Contains(hf.OddHeader, "не пересылать") {
		t.Errorf("метка в колонтитуле: %+v", hf)
	}
	withAnswers := w.adm.do(http.MethodGet, attempt+"pdf&answers=true", nil)
	expectPDF(t, withAnswers, "попытка PDF с ответами")
	if len(withAnswers.raw) <= len(w.adm.do(http.MethodGet, attempt+"pdf", nil).raw) {
		t.Error("PDF с ответами не больше PDF без них")
	}
	if n := w.count(`SELECT count(*) FROM report_access_log WHERE user_id = $1 AND report_type = 'attempt'
		AND params->>'answers' = 'true'`, adminID); n != 2 {
		t.Errorf("журнал выгрузок с ответами: %d", n)
	}

	// Права: чужой менеджер — 404, тестируемому — 403; свой отчёт тестируемого — PDF.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "ex"+w.tag, "Другой "+w.tag)})
	for _, path := range []string{personal + "pdf", attempt + "xlsx"} {
		expect(t, other.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		expect(t, c0.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	}
	expectPDF(t, c0.do(http.MethodGet, "/me/results/export", nil), "свои результаты")

	// FR-RA-3: выгрузки — в журнале с форматом.
	if n := w.count(`SELECT count(DISTINCT (report_type, format)) FROM report_access_log WHERE user_id = $1
		AND (report_type, format) IN (('personal', 'pdf'), ('personal', 'xlsx'), ('attempt', 'pdf'), ('attempt', 'xlsx'))`, adminID); n != 4 {
		t.Errorf("журнал выгрузок: %d", n)
	}
	if n := w.count(`SELECT count(*) FROM report_access_log l JOIN users u ON u.id = l.user_id
		WHERE u.login = $1 AND l.report_type = 'my_results' AND l.format = 'pdf'`, p0.login); n != 1 {
		t.Errorf("журнал выгрузки тестируемого: %d", n)
	}
}

// pdfImage — картинка в PDF; пробел перед /Image Typst ставит не всегда.
var pdfImage = regexp.MustCompile(`/Subtype\s*/Image`)

// NFR-P-6: персональный отчёт в PDF — p95 < 300 мс, считая чтение данных и логотипа.
// Запросы идут по одному: норма — для выгрузки без очереди.
func TestPersonalPDFLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("замер времени, пропущен с -short")
	}
	w := newAttemptWorld(t, 1)
	p := w.people[0]
	c := w.login(p)
	for i := range 5 {
		a, _ := w.assign(w.test("Замер "+itoa(int64(i))+" "+w.tag, "summary"), "password", p)
		passAttempt(t, c, a, i%2 == 0, false)
	}
	expect(t, w.adm.putLogo(pngFile(t)), http.StatusOK, "")
	t.Cleanup(func() { w.exec(`UPDATE settings SET value = '{}' WHERE key = 'organizer_requisites'`) })

	path := "/reports/examinees/" + itoa(p.id) + "/export?format=pdf"
	expectPDF(t, w.adm.do(http.MethodGet, path, nil), "прогрев")
	const runs = 40
	times := make([]time.Duration, 0, runs)
	for range runs {
		start := time.Now()
		r := w.adm.do(http.MethodGet, path, nil)
		times = append(times, time.Since(start))
		if r.status != http.StatusOK || !pdfImage.Match(r.raw) {
			t.Fatalf("PDF без логотипа: %d", r.status)
		}
	}
	p95 := percentile(times, 0.95)
	t.Logf("персональный отчёт PDF: p50 %v, p95 %v", percentile(times, 0.5), p95)
	if p95 > 300*time.Millisecond {
		t.Errorf("p95 %v > 300 мс (NFR-P-6)", p95)
	}
}

// sheetRows — строки листа книги.
func sheetRows(t *testing.T, f *excelize.File, sheet string) [][]string {
	t.Helper()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatalf("лист %q: %v", sheet, err)
	}
	return rows
}

// TestGroupExports — отчёт по проекту и результаты тестирования в файле (FR-RJ-1, FR-RJ-2,
// FR-RJ-5, FR-RJ-7, FR-RE-1, часть 6.3в).
func TestGroupExports(t *testing.T) {
	w := newAttemptWorld(t, 3)
	p0, p1, p2 := w.people[0], w.people[1], w.people[2]
	testA := w.test("Сводка А "+w.tag, "summary")
	testB := w.test("Сводка Б "+w.tag, "none")
	a0, _ := w.assign(testA, "password", p0)
	a1, _ := w.assign(testA, "password", p1)
	w.assign(testA, "password", p2)
	b0, _ := w.assign(testB, "password", p0)
	c0, c1 := w.login(p0), w.login(p1)
	failed := passAttempt(t, c0, a0, false, false)
	passAttempt(t, c1, a1, true, false)
	passAttempt(t, c0, b0, true, false)
	me := w.adm.do(http.MethodGet, "/me", nil).body
	adminID := int64(me["id"].(float64))
	w.exec(`UPDATE attempts SET annulled_at = now(), annulled_by = $2, annul_reason = 'Проверка' WHERE id = $1`, failed, adminID)

	// Отчёт по проекту: PDF и XLSX со сводкой (две строки и итог) и всеми тестируемыми.
	project := "/reports/projects/" + itoa(w.project) + "/export?format="
	expectPDF(t, w.adm.do(http.MethodGet, project+"pdf", nil), "проект PDF")
	r := w.adm.do(http.MethodGet, project+"xlsx", nil)
	expect(t, r, http.StatusOK, "")
	f := openXLSX(t, r)
	if names := f.GetSheetList(); len(names) != 2 || names[0] != "Сводка" || names[1] != "Тестируемые" {
		t.Fatalf("листы: %v", names)
	}
	total := findRow(t, f, "Сводка", 0, "Итого")
	if total[1] != "4" || total[4] != "2" || total[5] != "1" || total[6] != "2" {
		t.Errorf("итог сводки: %q", total)
	}
	all := sheetRows(t, f, "Тестируемые")
	if len(all) != indexOf(all, findRow(t, f, "Тестируемые", 0, "Тестируемый"))+1+4 {
		t.Errorf("строк тестируемых не 4: %q", sheetRows(t, f, "Тестируемые"))
	}
	// Отбор таблицы — как на экране: только тестирование Б.
	r = w.adm.do(http.MethodGet, project+"xlsx&test_id="+itoa(testB)+"&sort=-last", nil)
	expect(t, r, http.StatusOK, "")
	f = openXLSX(t, r)
	rows := sheetRows(t, f, "Тестируемые")
	// Колонки «Тестирование» при отборе по одному нет, как на экране.
	if i := indexOf(rows, findRow(t, f, "Тестируемые", 0, "Тестируемый")); len(rows) != i+2 || rows[i+1][1] != p0.login || slices.Contains(rows[i], "Тестирование") {
		t.Errorf("отбор по тестированию: %q", rows)
	}

	// Результаты тестирования: аналитика вопросов — у администратора.
	test := "/reports/tests/" + itoa(testA) + "/export?format="
	expectPDF(t, w.adm.do(http.MethodGet, test+"pdf", nil), "тестирование PDF")
	r = w.adm.do(http.MethodGet, test+"xlsx", nil)
	expect(t, r, http.StatusOK, "")
	f = openXLSX(t, r)
	if names := f.GetSheetList(); len(names) != 3 || names[2] != "Вопросы" {
		t.Fatalf("листы тестирования: %v", names)
	}
	if q := sheetRows(t, f, "Вопросы"); strings.Contains(strings.Join(q[len(q)-1], "|"), "правильный") {
		t.Errorf("правильные варианты без answers (решение 125): %q", q)
	}
	r = w.adm.do(http.MethodGet, test+"xlsx&answers=true", nil)
	expect(t, r, http.StatusOK, "")
	f = openXLSX(t, r)
	if q := sheetRows(t, f, "Вопросы"); !strings.Contains(strings.Join(q[len(q)-1], "|"), "правильный") {
		t.Errorf("варианты с ответами: %q", q)
	}
	// Метка — на каждом листе.
	for _, sheet := range f.GetSheetList() {
		findRow(t, f, sheet, 0, "Содержит правильные ответы — не пересылать")
	}
	expectPDF(t, w.adm.do(http.MethodGet, test+"pdf&answers=true", nil), "тестирование PDF с ответами")

	// Больше строк, чем собирается сразу, — отказ (решение 124).
	limit := service.MaxExportRows
	service.MaxExportRows = 1
	expect(t, w.adm.do(http.MethodGet, project+"pdf", nil), http.StatusConflict, "export_too_large")
	service.MaxExportRows = limit

	// Права: чужой менеджер — 404, тестируемому — 403.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "gx"+w.tag, "Другой "+w.tag)})
	for _, path := range []string{project + "pdf", test + "xlsx"} {
		expect(t, other.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		expect(t, c0.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	}
	if n := w.count(`SELECT count(DISTINCT (report_type, format)) FROM report_access_log WHERE user_id = $1
		AND (report_type, format) IN (('project', 'pdf'), ('project', 'xlsx'), ('test', 'pdf'), ('test', 'xlsx'))`, adminID); n != 4 {
		t.Errorf("журнал выгрузок: %d", n)
	}
}

func indexOf(rows [][]string, row []string) int {
	for i, r := range rows {
		if strings.Join(r, "\x00") == strings.Join(row, "\x00") {
			return i
		}
	}
	return -1
}

// TestProtocol — протокол проверки знаний (FR-RE-5, решение 129): PDF по отбору, права, журнал.
func TestProtocol(t *testing.T) {
	w := newAttemptWorld(t, 3)
	p0, p1, p2 := w.people[0], w.people[1], w.people[2]
	test := w.test("Протокол "+w.tag, "summary")
	a0, _ := w.assign(test, "password", p0)
	a1, _ := w.assign(test, "password", p1)
	w.assign(test, "password", p2)
	passAttempt(t, w.login(p0), a0, true, false)
	failed := passAttempt(t, w.login(p1), a1, false, false)
	me := w.adm.do(http.MethodGet, "/me", nil).body
	adminID := int64(me["id"].(float64))
	w.exec(`UPDATE assignments SET training_group = 'Группа 1' WHERE id = $1`, a0)
	w.exec(`UPDATE attempts SET annulled_at = now(), annulled_by = $2, annul_reason = 'Списывал' WHERE id = $1`, failed, adminID)
	w.exec(`UPDATE settings SET value = '{"name": "ТОО Организатор", "requisites": "БИН 123456789012\nг. Алматы"}' WHERE key = 'organizer_requisites'`)
	t.Cleanup(func() { w.exec(`UPDATE settings SET value = '{}' WHERE key = 'organizer_requisites'`) })

	// Учебные группы тестирования — для отбора на вкладке «Результаты».
	if g := w.adm.do(http.MethodGet, "/reports/tests/"+itoa(test), nil).body["training_groups"].([]any); len(g) != 1 || g[0] != "Группа 1" {
		t.Errorf("учебные группы: %v", g)
	}
	// Подразделение в отборе — без учёта регистра.
	w.exec(`UPDATE assignments SET examinee_department = 'Касса' WHERE id = $1`, a0)
	byDept := w.adm.do(http.MethodGet, "/reports/tests/"+itoa(test)+"?department="+url.QueryEscape("кАССА"), nil).body
	if n := byDept["stats"].(map[string]any)["assigned"]; n != float64(1) {
		t.Errorf("отбор по подразделению: %v", n)
	}
	path := "/reports/tests/" + itoa(test) + "/protocol"
	expectPDF(t, w.adm.do(http.MethodGet, path, nil), "протокол")
	expectPDF(t, w.adm.do(http.MethodGet, path+"?training_group="+url.QueryEscape("Группа 1"), nil), "протокол группы")
	r := w.adm.do(http.MethodGet, path, nil)
	if cd := r.header.Get("Content-Disposition"); !strings.Contains(cd, url.PathEscape("Протокол")) {
		t.Errorf("имя файла: %q", cd)
	}

	// Права: чужой менеджер — 404, тестируемому — 403; выгрузки — в журнале.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "pr"+w.tag, "Другой "+w.tag)})
	expect(t, other.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	expect(t, w.login(p2).do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	if n := w.count(`SELECT count(*) FROM report_access_log WHERE user_id = $1 AND report_type = 'protocol' AND format = 'pdf'
		AND params->>'test_id' = $2`, adminID, itoa(test)); n != 3 {
		t.Errorf("журнал протоколов: %d", n)
	}
	if n := w.count(`SELECT count(*) FROM report_access_log WHERE user_id = $1 AND report_type = 'protocol'
		AND params->>'training_group' = 'Группа 1'`, adminID); n != 1 {
		t.Errorf("журнал протокола группы: %d", n)
	}
}

// TestProtocolLatency — протокол на 100 сотрудников с логотипом: p95 < 1 с (NFR-P-6).
func TestProtocolLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("замер времени, пропущен с -short")
	}
	w := newAttemptWorld(t, 100)
	test := w.test("Замер протокола "+w.tag, "summary")
	ids := make([]int64, len(w.people))
	for i, p := range w.people {
		ids[i] = p.id
	}
	r := w.adm.do(http.MethodPost, "/assignments", map[string]any{
		"test_id": test, "examinee_ids": ids, "time_zone": "Asia/Almaty", "access_method": "password",
		"ends_at": time.Now().AddDate(0, 0, 2).Format("2006-01-02T15:04"),
	})
	expect(t, r, http.StatusCreated, "")
	// Результаты — прямо в базе: прохождение сотни попыток через API здесь не проверяется.
	w.exec(`UPDATE assignments SET training_group = 'Группа ' || (id % 4) WHERE test_id = $1`, test)
	w.exec(`INSERT INTO attempts (assignment_id, number, lang, status, started_at, deadline_at, finished_at, finish_reason,
		score, max_score, percent, passed, examinee_position, examinee_department)
		SELECT id, 1, 'ru', 'finished', now() - interval '20 minutes', now() + interval '10 minutes', now() - interval '5 minutes',
		       'user', id % 4, 3, round((id % 4) * 100 / 3.0, 2), id % 4 >= 3, 'Бухгалтер-расчётчик', 'Отдел расчёта заработной платы'
		FROM assignments WHERE test_id = $1`, test)
	expect(t, w.adm.putLogo(pngFile(t)), http.StatusOK, "")
	t.Cleanup(func() { w.exec(`UPDATE settings SET value = '{}' WHERE key = 'organizer_requisites'`) })

	path := "/reports/tests/" + itoa(test) + "/protocol"
	expectPDF(t, w.adm.do(http.MethodGet, path, nil), "протокол 100")
	const runs = 20
	times := make([]time.Duration, 0, runs)
	for range runs {
		start := time.Now()
		r := w.adm.do(http.MethodGet, path, nil)
		times = append(times, time.Since(start))
		if r.status != http.StatusOK || !pdfImage.Match(r.raw) {
			t.Fatalf("PDF без логотипа: %d", r.status)
		}
	}
	p95 := percentile(times, 0.95)
	t.Logf("протокол на 100 сотрудников: p50 %v, p95 %v", percentile(times, 0.5), p95)
	if p95 > time.Second {
		t.Errorf("p95 %v > 1 с (NFR-P-6)", p95)
	}
}
