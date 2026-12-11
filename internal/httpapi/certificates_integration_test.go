//go:build integration

package httpapi

import (
	"net/http"
	"net/url"
	"regexp"
	"testing"
	"time"
)

var certNumber = regexp.MustCompile(`^\d{4}-\d{6}$`)

// TestCertificates — сертификаты (FR-RE-6, решение 130): выдача при сдаче и при включении
// у назначенного тестирования, переход к следующей сдавшей попытке после аннулирования,
// реестр, PDF, свой сертификат тестируемого, права и формат номера.
func TestCertificates(t *testing.T) {
	w := newAttemptWorld(t, 3)
	p0, p1, p2 := w.people[0], w.people[1], w.people[2]
	c0, c1, c2 := w.login(p0), w.login(p1), w.login(p2)
	certOf := func(attempt int64) map[string]any {
		t.Helper()
		r := w.adm.do(http.MethodGet, "/attempts/"+itoa(attempt), nil)
		expect(t, r, http.StatusOK, "")
		c, _ := r.body["certificate"].(map[string]any)
		return c
	}

	// Выдача выключена: сдавший сертификата не получает; включение у назначенного
	// тестирования выдаёт его сразу (решение 130), повтор ничего не меняет.
	late := w.test("Без сертификатов "+w.tag, "summary")
	a0, _ := w.assign(late, "password", p0)
	passed0 := passAttempt(t, c0, a0, true, false)
	if certOf(passed0) != nil {
		t.Fatal("сертификат без выдачи")
	}
	path := "/tests/" + itoa(late) + "/certificates"
	r := w.adm.do(http.MethodPut, path, map[string]any{"issue_certificate": true})
	expect(t, r, http.StatusOK, "")
	if r.body["issued"] != float64(1) || r.body["test"].(map[string]any)["issue_certificate"] != true {
		t.Errorf("включение: %v", r.body)
	}
	first := certOf(passed0)
	if first == nil || !certNumber.MatchString(first["number"].(string)) || first["revoked_at"] != nil {
		t.Fatalf("сертификат задним числом: %v", first)
	}
	if r := w.adm.do(http.MethodPut, path, map[string]any{"issue_certificate": true}); r.body["issued"] != float64(0) {
		t.Errorf("повтор включения: %v", r.body)
	}

	// Выдача включена до прохождения: сертификат — первой сдавшей попытке; несданная — без него.
	test := w.test("С сертификатами "+w.tag, "summary")
	expect(t, w.adm.do(http.MethodPut, "/tests/"+itoa(test)+"/certificates", map[string]any{"issue_certificate": true}), http.StatusOK, "")
	a1, _ := w.assign(test, "password", p1)
	a2, _ := w.assign(test, "password", p2)
	failed2 := passAttempt(t, c2, a2, false, false)
	if certOf(failed2) != nil {
		t.Error("сертификат за несданную попытку")
	}
	pass1 := passAttempt(t, c1, a1, true, false)
	pass2 := passAttempt(t, c1, a1, true, false)
	cert1 := certOf(pass1)
	if cert1 == nil || certOf(pass2) != nil || cert1["number"] == first["number"] {
		t.Fatalf("сертификат первой сдавшей: %v, вторая: %v", cert1, certOf(pass2))
	}

	// Тестируемый видит свой сертификат в результатах и скачивает его; чужой — 404.
	var mine map[string]any
	for _, x := range c1.do(http.MethodGet, "/me/results", nil).body["items"].([]any) {
		if m := x.(map[string]any); m["attempt_id"] == float64(pass1) {
			mine, _ = m["certificate"].(map[string]any)
		}
	}
	if mine == nil || mine["number"] != cert1["number"] {
		t.Fatalf("свои результаты: %v", mine)
	}
	if res := c1.do(http.MethodGet, attemptURL(pass1, "/result"), nil); res.body["certificate"].(map[string]any)["id"] != cert1["id"] {
		t.Errorf("результат попытки: %v", res.body["certificate"])
	}
	mineURL := "/me/certificates/" + itoa(int64(cert1["id"].(float64))) + "/pdf"
	expectPDF(t, c1.do(http.MethodGet, mineURL, nil), "свой сертификат")
	expect(t, c2.do(http.MethodGet, mineURL, nil), http.StatusNotFound, "not_found")

	// Аннулирование: сертификат недействителен, он переходит ко второй сдавшей попытке;
	// отмена возвращает прежний под тем же номером.
	expect(t, w.adm.do(http.MethodPost, "/attempts/annul", map[string]any{"attempt_ids": []int64{pass1}, "reason": "Подсказки"}), http.StatusNoContent, "")
	if c := certOf(pass1); c["revoked_at"] == nil || c["number"] != cert1["number"] {
		t.Errorf("отозванный: %v", c)
	}
	cert2 := certOf(pass2)
	if cert2 == nil || cert2["number"] == cert1["number"] {
		t.Fatalf("сертификат второй попытки: %v", cert2)
	}
	expect(t, c1.do(http.MethodGet, mineURL, nil), http.StatusNotFound, "not_found")
	rows := w.adm.do(http.MethodGet, "/reports/projects/"+itoa(w.project)+"/rows?test_id="+itoa(test)+"&limit=10", nil)
	expect(t, rows, http.StatusOK, "")
	found := false
	for _, x := range rows.body["items"].([]any) {
		m := x.(map[string]any)
		if m["id"] == float64(a1) {
			found = m["certificate"].(map[string]any)["number"] == cert2["number"]
		} else if m["certificate"] != nil {
			t.Errorf("сертификат у несдавшего: %v", m)
		}
	}
	if !found {
		t.Error("сертификат в таблице тестируемых")
	}
	expect(t, w.adm.do(http.MethodPost, "/attempts/"+itoa(pass1)+"/restore", map[string]any{"reason": "Ошибка"}), http.StatusNoContent, "")
	if c := certOf(pass1); c["revoked_at"] != nil || c["number"] != cert1["number"] {
		t.Errorf("после отмены: %v", c)
	}

	// Реестр: отбор, поиск по номеру, недействительные; PDF, в том числе недействительного.
	list := w.adm.do(http.MethodGet, "/certificates?test_id="+itoa(test), nil)
	expect(t, list, http.StatusOK, "")
	if list.body["total"] != float64(2) {
		t.Errorf("реестр тестирования: %v", list.body["total"])
	}
	byNumber := w.adm.do(http.MethodGet, "/certificates?q="+url.QueryEscape(cert2["number"].(string)), nil)
	if items := byNumber.body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["attempt"].(map[string]any)["id"] != float64(pass2) {
		t.Errorf("поиск по номеру: %v", items)
	}
	expect(t, w.adm.do(http.MethodPost, "/attempts/annul", map[string]any{"attempt_ids": []int64{pass2}, "reason": "Подсказки"}), http.StatusNoContent, "")
	revoked := w.adm.do(http.MethodGet, "/certificates?status=revoked&test_id="+itoa(test), nil)
	if revoked.body["total"] != float64(1) {
		t.Errorf("недействительные: %v", revoked.body)
	}
	staffURL := "/certificates/" + itoa(int64(cert2["id"].(float64))) + "/pdf"
	expectPDF(t, w.adm.do(http.MethodGet, staffURL, nil), "недействительный сертификат")

	// Права: чужой менеджер — 404 и пустой реестр, тестируемому — 403; выгрузки — в журнале.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "cr"+w.tag, "Другой "+w.tag)})
	expect(t, other.do(http.MethodGet, staffURL, nil), http.StatusNotFound, "not_found")
	if r := other.do(http.MethodGet, "/certificates?test_id="+itoa(test), nil); r.body["total"] != float64(0) {
		t.Errorf("чужой реестр: %v", r.body)
	}
	expect(t, c1.do(http.MethodGet, staffURL, nil), http.StatusForbidden, "forbidden")
	if n := w.count(`SELECT count(*) FROM report_access_log WHERE report_type = 'certificate' AND format = 'pdf'
		AND params->>'number' = $1`, cert2["number"]); n != 1 {
		t.Errorf("журнал выгрузок: %d", n)
	}

	// Архивное тестирование не меняется.
	expect(t, w.adm.do(http.MethodPost, "/tests/"+itoa(late)+"/archive", nil), http.StatusOK, "")
	expect(t, w.adm.do(http.MethodPut, path, map[string]any{"issue_certificate": false}), http.StatusConflict, "test_archived")
}

// TestCertificateFormat — формат номера в настройках (FR-RE-6): проверка и новые номера.
func TestCertificateFormat(t *testing.T) {
	w := newAttemptWorld(t, 1)
	examinee := w.login(w.people[0])
	t.Cleanup(func() { w.exec(`DELETE FROM settings WHERE key = 'certificate_number_format'`) })
	expect(t, w.adm.do(http.MethodGet, "/settings/certificates", nil), http.StatusOK, "")
	for _, bad := range []string{"{seq}", "{year}", "{year}/{seq}", "{year}-{seq}-{seq}", "{year}-{seq:010}", ""} {
		expect(t, w.adm.do(http.MethodPut, "/settings/certificates", map[string]any{"number_format": bad}),
			http.StatusUnprocessableEntity, "validation_failed")
	}
	r := w.adm.do(http.MethodPut, "/settings/certificates", map[string]any{"number_format": "ЦС-{year}-{seq:04}"})
	expect(t, r, http.StatusOK, "")
	year := time.Now().Year()
	if r.body["example"] != "ЦС-"+itoa(int64(year))+"-0123" {
		t.Errorf("пример: %v", r.body)
	}
	expect(t, examinee.do(http.MethodGet, "/settings/certificates", nil), http.StatusForbidden, "forbidden")

	test := w.test("Формат "+w.tag, "summary")
	expect(t, w.adm.do(http.MethodPut, "/tests/"+itoa(test)+"/certificates", map[string]any{"issue_certificate": true}), http.StatusOK, "")
	a, _ := w.assign(test, "password", w.people[0])
	id := passAttempt(t, examinee, a, true, false)
	c := w.adm.do(http.MethodGet, "/attempts/"+itoa(id), nil).body["certificate"].(map[string]any)
	if !regexp.MustCompile(`^ЦС-\d{4}-\d{4,}$`).MatchString(c["number"].(string)) {
		t.Errorf("номер в новом формате: %v", c["number"])
	}
}

// TestCertificatePDFLatency — сертификат с логотипом: p95 < 300 мс (NFR-P-6).
func TestCertificatePDFLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("замер времени, пропущен с -short")
	}
	w := newAttemptWorld(t, 1)
	test := w.test("Замер сертификата "+w.tag, "summary")
	expect(t, w.adm.do(http.MethodPut, "/tests/"+itoa(test)+"/certificates", map[string]any{"issue_certificate": true}), http.StatusOK, "")
	a, _ := w.assign(test, "password", w.people[0])
	id := passAttempt(t, w.login(w.people[0]), a, true, false)
	expect(t, w.adm.putLogo(pngFile(t)), http.StatusOK, "")
	t.Cleanup(func() { w.exec(`UPDATE settings SET value = '{}' WHERE key = 'organizer_requisites'`) })
	cert := w.adm.do(http.MethodGet, "/attempts/"+itoa(id), nil).body["certificate"].(map[string]any)
	path := "/certificates/" + itoa(int64(cert["id"].(float64))) + "/pdf"
	expectPDF(t, w.adm.do(http.MethodGet, path, nil), "сертификат")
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
	t.Logf("сертификат PDF: p50 %v, p95 %v", percentile(times, 0.5), p95)
	if p95 > 300*time.Millisecond {
		t.Errorf("p95 %v > 300 мс (NFR-P-6)", p95)
	}
}
