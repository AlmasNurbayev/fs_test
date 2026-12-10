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

// passAttempt проходит попытку: все ответы верные или все неверные; open — не завершать.
func passAttempt(t *testing.T, c *client, assignment int64, right, open bool) int64 {
	t.Helper()
	r := start(c, assignment)
	expect(t, r, http.StatusCreated, "")
	id := int64(r.body["id"].(float64))
	if open {
		return id
	}
	for position := 1; position <= 3; position++ {
		q := issue(t, c, id, position)
		keys := q.right()
		if !right {
			keys = nil
			for text, key := range q.keys {
				if text == "П-нет" || text == "В-три" || text == "Т-нет" {
					keys = append(keys, key)
				}
			}
		}
		expect(t, answer(c, id, position, position, keys...), http.StatusOK, "")
	}
	expect(t, c.do(http.MethodPost, attemptURL(id, "/finish"), nil), http.StatusOK, "")
	return id
}

// FR-RP-1, FR-RP-4, FR-RJ-1, FR-RJ-2, FR-CL-6, FR-AN-3, решение 116: отчёты на экране.
func TestReports(t *testing.T) {
	w := newAttemptWorld(t, 3)
	p0, p1, p2 := w.people[0], w.people[1], w.people[2]
	testA := w.test("Отчёт А", "summary")
	testB := w.test("Отчёт Б", "none")
	a0, _ := w.assign(testA, "password", p0)
	a1, _ := w.assign(testA, "password", p1)
	a2, _ := w.assign(testA, "password", p2)
	b0, _ := w.assign(testB, "password", p0)

	c0, c1 := w.login(p0), w.login(p1)
	failed := passAttempt(t, c0, a0, false, false)
	passAttempt(t, c1, a1, true, false)
	passAttempt(t, c0, b0, true, true)
	adminID := int64(w.adm.do(http.MethodGet, "/me", nil).body["id"].(float64))
	w.exec(`UPDATE attempts SET annulled_at = now(), annulled_by = $2, annul_reason = 'Проверка' WHERE id = $1`, failed, adminID)

	// FR-RJ-1: сводка по тестированиям; аннулированная попытка не входит в баллы и «сдали».
	r := w.adm.do(http.MethodGet, "/reports/projects/"+itoa(w.project), nil)
	expect(t, r, http.StatusOK, "")
	tests := r.body["tests"].([]any)
	if len(tests) != 2 {
		t.Fatalf("тестирований в сводке: %v", tests)
	}
	stats := map[float64]map[string]any{}
	for _, x := range tests {
		s := x.(map[string]any)
		stats[s["test_id"].(float64)] = s
	}
	sa := stats[float64(testA)]
	if sa["assigned"] != 3.0 || sa["started"] != 2.0 || sa["finished"] != 2.0 || sa["passed"] != 1.0 ||
		sa["annulled"] != 1.0 || sa["attempts"] != 1.0 || sa["mean_percent"] != 100.0 || sa["median_percent"] != 100.0 {
		t.Errorf("тестирование А: %v", sa)
	}
	if d := sa["distribution"].([]any); d[9] != 1.0 || d[0] != 0.0 {
		t.Errorf("распределение: %v", d)
	}
	if sb := stats[float64(testB)]; sb["started"] != 1.0 || sb["finished"] != 0.0 || sb["mean_percent"] != nil {
		t.Errorf("тестирование Б: %v", sb)
	}
	total := r.body["total"].(map[string]any)
	if total["assigned"] != 4.0 || total["started"] != 3.0 || total["test_id"] != nil {
		t.Errorf("итог: %v", total)
	}
	future := url.Values{"from": {"2999-01-01T00:00:00Z"}}
	if r := w.adm.do(http.MethodGet, "/reports/projects/"+itoa(w.project)+"?"+future.Encode(), nil); r.body["total"].(map[string]any)["assigned"] != 0.0 {
		t.Errorf("период по дате назначения: %v", r.body["total"])
	}

	// FR-RJ-7: сводка по одному тестированию — та же строка, что в сводке проекта.
	r = w.adm.do(http.MethodGet, "/reports/tests/"+itoa(testA), nil)
	expect(t, r, http.StatusOK, "")
	if st := r.body["stats"].(map[string]any); st["assigned"] != 3.0 || st["passed"] != 1.0 || st["annulled"] != 1.0 ||
		r.body["test"].(map[string]any)["project_id"] != float64(w.project) {
		t.Errorf("отчёт по тестированию: %v", r.body)
	}

	// FR-RJ-5: аналитика вопросов — только действительная попытка (аннулированная не входит).
	r = w.adm.do(http.MethodGet, "/reports/tests/"+itoa(testA)+"/questions", nil)
	expect(t, r, http.StatusOK, "")
	questions := attemptItems(r)
	if len(questions) != 3 {
		t.Fatalf("вопросов в аналитике: %v", questions)
	}
	for _, q := range questions {
		if q["issued"] != 1.0 || q["answered"] != 1.0 || q["correct"] != 1.0 || q["score_percent"] != 100.0 {
			t.Errorf("вопрос %v: %v", q["question_id"], q)
		}
		for _, o := range q["options"].([]any) {
			opt := o.(map[string]any)
			if want := map[bool]float64{true: 1, false: 0}[opt["correct"].(bool)]; opt["chosen"] != want {
				t.Errorf("вариант %v выбран %v раз", opt["text"], opt["chosen"])
			}
		}
	}
	if r := w.adm.do(http.MethodGet, "/reports/tests/"+itoa(testA)+"/questions?"+future.Encode(), nil); len(attemptItems(r)) != 0 {
		t.Errorf("аналитика за пустой период: %v", r.body)
	}

	// FR-RJ-2: таблица — последний и лучший по действительным попыткам, число попыток с аннулированными.
	r = w.adm.do(http.MethodGet, "/reports/projects/"+itoa(w.project)+"/rows?test_id="+itoa(testA), nil)
	expect(t, r, http.StatusOK, "")
	rows := attemptItems(r)
	if len(rows) != 3 || r.body["total"] != 3.0 {
		t.Fatalf("строк: %v", rows)
	}
	byPerson := map[float64]map[string]any{}
	for _, x := range rows {
		byPerson[x["examinee_id"].(float64)] = x
	}
	if x := byPerson[float64(p0.id)]; x["last"] != nil || x["best"] != nil || x["attempts_used"] != 1.0 || x["annulled_attempts"] != 1.0 || x["status"] != "annulled" {
		t.Errorf("аннулированный: %v", x)
	}
	if x := byPerson[float64(p1.id)]; x["best"].(map[string]any)["percent"] != 100.0 || x["last"].(map[string]any)["passed"] != true || x["status"] != "passed" {
		t.Errorf("сдавший: %v", x)
	}
	if x := byPerson[float64(p2.id)]; x["status"] != "not_started" || x["attempts_used"] != 0.0 {
		t.Errorf("не начавший: %v", x)
	}
	r = w.adm.do(http.MethodGet, "/reports/projects/"+itoa(w.project)+"/rows?status=passed&sort=-best", nil)
	if got := attemptItems(r); len(got) != 1 || got[0]["examinee_id"] != float64(p1.id) {
		t.Errorf("фильтр по статусу: %v", got)
	}

	// FR-RP-1: персональный отчёт — назначения сотрудника с попытками.
	r = w.adm.do(http.MethodGet, "/reports/examinees/"+itoa(p0.id), nil)
	expect(t, r, http.StatusOK, "")
	items := attemptItems(r)
	if byProject := w.adm.do(http.MethodGet, "/reports/examinees/"+itoa(p0.id)+"?project_id=999999999", nil); len(attemptItems(byProject)) != 0 {
		t.Errorf("отбор по проекту: %v", byProject.body)
	}
	if len(items) != 2 || r.body["examinee"].(map[string]any)["login"] != p0.login {
		t.Fatalf("персональный отчёт: %v", r.body)
	}
	for _, it := range items {
		attempts := it["attempts"].([]any)
		if len(attempts) != 1 {
			t.Errorf("попыток в назначении %v: %d", it["id"], len(attempts))
			continue
		}
		at := attempts[0].(map[string]any)
		switch it["test_id"] {
		case float64(testA):
			if at["annulment"] == nil {
				t.Errorf("аннулированная попытка без пометки: %v", at)
			}
		case float64(testB):
			if at["status"] != "in_progress" {
				t.Errorf("идущая попытка: %v", at)
			}
		}
	}

	// FR-CL-6: сводка клиента по всем его проектам.
	clientID := int64(w.adm.do(http.MethodGet, "/projects/"+itoa(w.project), nil).body["client_id"].(float64))
	r = w.adm.do(http.MethodGet, "/reports/clients/"+itoa(clientID), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["total"].(map[string]any)["assigned"] != 4.0 || len(r.body["tests"].([]any)) != 2 {
		t.Errorf("сводка клиента: %v", r.body)
	}

	// FR-RP-4, FR-T-10, FR-AN-5: свои результаты тестируемого.
	r = c0.do(http.MethodGet, "/me/results", nil)
	expect(t, r, http.StatusOK, "")
	for _, x := range attemptItems(r) {
		if x["score"] != nil || x["percent"] != nil || x["passed"] != nil {
			t.Errorf("баллы при аннулировании, «none» или идущей попытке: %v", x)
		}
		if x["assignment_id"] == float64(a0) && x["annulled"] != true {
			t.Errorf("аннулированная: %v", x)
		}
	}
	// Решение 120: итог последней попытки на карточке — в объёме FR-T-10.
	byAssignment := map[float64]map[string]any{}
	for _, x := range attemptItems(c0.do(http.MethodGet, "/me/assignments", nil)) {
		byAssignment[x["id"].(float64)] = x
	}
	if res, _ := byAssignment[float64(a0)]["result"].(map[string]any); res == nil || res["annulled"] != true || res["percent"] != nil {
		t.Errorf("карточка аннулированной попытки: %v", byAssignment[float64(a0)])
	}
	if res := byAssignment[float64(b0)]["result"]; res != nil {
		t.Errorf("у идущей попытки итога нет: %v", res)
	}
	if mine := attemptItems(c1.do(http.MethodGet, "/me/assignments", nil)); len(mine) != 1 {
		t.Errorf("назначения сдавшего: %v", mine)
	} else if res, _ := mine[0]["result"].(map[string]any); res == nil || res["percent"] != 100.0 || res["passed"] != true ||
		res["review"] != false || res["annulled"] != false {
		t.Errorf("карточка сдавшего (summary): %v", mine[0])
	}
	r = c1.do(http.MethodGet, "/me/results", nil)
	if mine := attemptItems(r); len(mine) != 1 || mine[0]["percent"] != 100.0 || mine[0]["passed"] != true {
		t.Errorf("свой результат (summary): %v", mine)
	}

	// FR-RA-2: чужой менеджер отчётов не видит, тестируемому они закрыты; FR-RA-3 — журнал.
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "rp"+w.tag, "Другой "+w.tag)})
	for _, path := range []string{"/reports/projects/" + itoa(w.project), "/reports/projects/" + itoa(w.project) + "/rows",
		"/reports/examinees/" + itoa(p0.id), "/reports/clients/" + itoa(clientID), "/reports/tests/" + itoa(testA),
		"/reports/tests/" + itoa(testA) + "/questions"} {
		expect(t, other.do(http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		expect(t, c0.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	}
	if n := w.count(`SELECT count(DISTINCT report_type) FROM report_access_log WHERE user_id = $1
		AND report_type IN ('project', 'project_rows', 'personal', 'client_summary', 'test', 'question_stats')`, adminID); n != 6 {
		t.Errorf("журнал просмотров: %d", n)
	}

	// Сессия по ссылке видит только попытку своей ссылки (решение 116).
	// Смена пароля при первом входе завершает другие сессии — сначала вход по паролю.
	c2 := w.login(p2)
	passAttempt(t, c2, a2, true, true)
	l2, token := w.assign(testB, "link", p2)
	lc := w.byLink(token)
	passAttempt(t, lc, l2, true, false)
	if mine := attemptItems(c2.do(http.MethodGet, "/me/results", nil)); len(mine) != 2 {
		t.Errorf("свои попытки по паролю: %v", mine)
	}
	r = lc.do(http.MethodGet, "/me/results", nil)
	expect(t, r, http.StatusOK, "")
	if mine := attemptItems(r); len(mine) != 1 || mine[0]["assignment_id"] != float64(l2) {
		t.Errorf("по ссылке — только своя попытка: %v", mine)
	}
}
