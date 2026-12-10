//go:build integration

package httpapi

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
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

	// Детализация: PDF и XLSX; пояснения и правильные варианты — у администратора.
	attempt := "/attempts/" + itoa(passed) + "/export?format="
	expectPDF(t, w.adm.do(http.MethodGet, attempt+"pdf", nil), "попытка PDF")
	expectPDF(t, w.adm.do(http.MethodGet, "/attempts/"+itoa(failed)+"/export?format=pdf", nil), "аннулированная попытка PDF")
	r = w.adm.do(http.MethodGet, attempt+"xlsx", nil)
	expect(t, r, http.StatusOK, "")
	f = openXLSX(t, r)
	head := findRow(t, f, "Попытка", 0, "№")
	if head[len(head)-1] != "Пояснение" {
		t.Errorf("заголовки детализации: %q", head)
	}
	q := findRow(t, f, "Попытка", 0, "1")
	if q[2] != "Жирный вопрос #set page(width: 1pt)" || !strings.Contains(q[3], "выбран, правильный") {
		t.Errorf("вопрос в XLSX: %q", q)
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
