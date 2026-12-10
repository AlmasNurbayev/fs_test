//go:build integration

package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// listAttempts — список попыток с фильтрами.
func listAttempts(t *testing.T, c *client, query url.Values) resp {
	t.Helper()
	r := c.do(http.MethodGet, "/attempts?"+query.Encode(), nil)
	expect(t, r, http.StatusOK, "")
	return r
}

func attemptItems(r resp) []map[string]any {
	var out []map[string]any
	for _, x := range r.body["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

// FR-R-1, FR-RP-3, FR-AC-9, FR-RA-2, FR-RA-3: список попыток, детализация и журнал событий
// для сотрудников, область видимости по клиентам и журнал просмотров.
func TestAttemptResults(t *testing.T) {
	w := newAttemptWorld(t, 2)
	a, b := w.people[0], w.people[1]
	test := w.test("Результаты", "summary")
	mine, _ := w.assign(test, "password", a)
	theirs, _ := w.assign(test, "password", b)

	// Сотрудник a проходит: на «Первый» отвечает верно, на остальные — неверно.
	c := w.login(a)
	r := start(c, mine)
	expect(t, r, http.StatusCreated, "")
	finished := int64(r.body["id"].(float64))
	for position := 1; position <= 3; position++ {
		q := issue(t, c, finished, position)
		keys := []string{}
		if q.prefix("Первый") {
			keys = q.right()
		} else {
			for text, key := range q.keys {
				if text == "В-три" || text == "Т-нет" {
					keys = append(keys, key)
				}
			}
		}
		expect(t, answer(c, finished, position, position, keys...), http.StatusOK, "")
	}
	expect(t, c.do(http.MethodPost, attemptURL(finished, "/finish"), nil), http.StatusOK, "")
	// Сотрудник b начал и не закончил.
	r = start(w.login(b), theirs)
	expect(t, r, http.StatusCreated, "")
	running := int64(r.body["id"].(float64))

	byTest := url.Values{"test_id": {itoa(test)}}
	items := attemptItems(listAttempts(t, w.adm, byTest))
	if len(items) != 2 || int64(items[0]["id"].(float64)) != running || int64(items[1]["id"].(float64)) != finished {
		t.Fatalf("по умолчанию — сначала последние начатые: %v", items)
	}
	done := items[1]
	if done["status"] != "finished" || done["score"] != 1.0 || done["max_score"] != 4.0 || done["percent"] != 25.0 ||
		done["passed"] != false || done["annulment"] != nil || done["spent_sec"] == nil || done["full_name"] == nil {
		t.Errorf("завершённая попытка: %v", done)
	}
	if items[0]["status"] != "in_progress" || items[0]["score"] != nil || items[0]["finished_at"] != nil {
		t.Errorf("идущая попытка: %v", items[0])
	}
	for name, q := range map[string]url.Values{
		"status":        {"test_id": {itoa(test)}, "status": {"finished"}},
		"passed":        {"test_id": {itoa(test)}, "passed": {"false"}},
		"q":             {"test_id": {itoa(test)}, "q": {a.login}},
		"assignment_id": {"assignment_id": {itoa(mine)}},
		"examinee_id":   {"examinee_id": {itoa(a.id)}},
	} {
		if got := attemptItems(listAttempts(t, w.adm, q)); len(got) != 1 || int64(got[0]["id"].(float64)) != finished {
			t.Errorf("фильтр %s: %v", name, got)
		}
	}
	if got := listAttempts(t, w.adm, url.Values{"test_id": {itoa(test)}, "from": {"2999-01-01T00:00:00Z"}}); got.body["total"] != 0.0 {
		t.Errorf("период: %v", got.body)
	}

	// FR-AN-4: аннулированная показывается с пометкой, фильтр скрывает её (само аннулирование — этап 7).
	adminID := w.adm.do(http.MethodGet, "/me", nil).body["id"].(float64)
	w.exec(`UPDATE attempts SET annulled_at = now(), annulled_by = $2, annul_reason = 'Списывал' WHERE id = $1`, finished, int64(adminID))
	only := attemptItems(listAttempts(t, w.adm, url.Values{"test_id": {itoa(test)}, "annulled": {"true"}}))
	if len(only) != 1 || only[0]["annulment"].(map[string]any)["reason"] != "Списывал" || only[0]["annulment"].(map[string]any)["by"] == nil {
		t.Errorf("аннулированные: %v", only)
	}
	if got := attemptItems(listAttempts(t, w.adm, url.Values{"test_id": {itoa(test)}, "annulled": {"false"}})); len(got) != 1 || int64(got[0]["id"].(float64)) != running {
		t.Errorf("без аннулированных: %v", got)
	}

	// FR-RP-3: детализация — вопросы в порядке выдачи, выбор, баллы и правильные ответы.
	r = w.adm.do(http.MethodGet, "/attempts/"+itoa(finished), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["show_correct"] != true || r.body["lang"] != "ru" {
		t.Fatalf("детализация: %v", r.body)
	}
	questions := r.body["questions"].([]any)
	if len(questions) != 3 {
		t.Fatalf("вопросов: %d", len(questions))
	}
	for i, x := range questions {
		q := x.(map[string]any)
		if q["position"] != float64(i+1) || q["status"] != "answered" {
			t.Errorf("вопрос %d: %v", i+1, q)
		}
		var selected, correct []string
		for _, o := range q["options"].([]any) {
			opt := o.(map[string]any)
			if opt["selected"] == true {
				selected = append(selected, opt["text"].(string))
			}
			if opt["correct"] == true {
				correct = append(correct, opt["text"].(string))
			}
		}
		text := q["text"].(string)
		switch text {
		case "Первый " + w.tag:
			if q["score"] != 1.0 || q["explanation"] != "Пояснение первого" || !slices.Equal(selected, correct) {
				t.Errorf("первый: %v", q)
			}
		case "Второй " + w.tag:
			if q["score"] != 0.0 || q["weight"] != 2.0 || !slices.Equal(selected, []string{"В-три"}) || len(correct) != 2 {
				t.Errorf("второй: %v; выбрано %v, верно %v", q, selected, correct)
			}
		case "Третий " + w.tag:
			if len(q["image_ids"].([]any)) != 1 || !slices.Equal(selected, []string{"Т-нет"}) {
				t.Errorf("третий: %v", q)
			}
		default:
			t.Errorf("неизвестный вопрос: %v", q)
		}
	}

	// FR-AC-9: журнал событий попытки.
	r = w.adm.do(http.MethodGet, "/attempts/"+itoa(finished)+"/events", nil)
	expect(t, r, http.StatusOK, "")
	var types []string
	for _, x := range r.body["items"].([]any) {
		types = append(types, x.(map[string]any)["type"].(string))
	}
	if len(types) == 0 || types[0] != "start" || types[len(types)-1] != "finish" ||
		!slices.Contains(types, "issue") || !slices.Contains(types, "answer") {
		t.Errorf("журнал: %v", types)
	}

	// FR-RA-3: каждый просмотр — в журнале просмотров.
	if n := w.count(`SELECT count(DISTINCT report_type) FROM report_access_log
		WHERE user_id = $1 AND report_type IN ('attempts', 'attempt', 'attempt_events') AND format = 'screen'`, int64(adminID)); n != 3 {
		t.Errorf("журнал просмотров: %d видов отчётов", n)
	}

	// FR-RA-2: менеджер другого клиента попыток не видит, своего — видит.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "ro"+w.tag, "Другой "+w.tag)})
	if got := listAttempts(t, other, byTest); got.body["total"] != 0.0 {
		t.Errorf("чужой менеджер видит попытки: %v", got.body)
	}
	expect(t, other.do(http.MethodGet, "/attempts/"+itoa(finished), nil), http.StatusNotFound, "not_found")
	expect(t, other.do(http.MethodGet, "/attempts/"+itoa(finished)+"/events", nil), http.StatusNotFound, "not_found")
	client := int64(done["client_id"].(float64))
	own := w.e.staff(w.adm, []string{"manager"}, []int64{client})
	if got := listAttempts(t, own, byTest); got.body["total"] != 2.0 {
		t.Errorf("свой менеджер: %v", got.body)
	}
	if r := own.do(http.MethodGet, "/attempts/"+itoa(finished), nil); r.status != http.StatusOK || r.body["show_correct"] != true {
		t.Errorf("менеджер видит правильные ответы (решение 85): %d %v", r.status, r.body["show_correct"])
	}
	// Тестируемому раздел сотрудников закрыт.
	expect(t, c.do(http.MethodGet, "/attempts", nil), http.StatusForbidden, "forbidden")
	expect(t, c.do(http.MethodGet, "/attempts/"+itoa(finished), nil), http.StatusForbidden, "forbidden")
}
