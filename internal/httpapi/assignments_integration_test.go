//go:build integration

// Интеграционные тесты назначений (FR-AS-1…7, решения 92–94).
package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAssignments(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "aso"+tag, "Свой назначений "+tag)
	other := newClient(t, adm, "asf"+tag, "Чужой назначений "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})
	stranger := e.staff(adm, []string{"manager"}, []int64{other})

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	people := func(clientID int64, names ...string) []int64 {
		t.Helper()
		var list []map[string]any
		for _, n := range names {
			list = append(list, map[string]any{"full_name": n})
		}
		r := adm.do(http.MethodPost, "/clients/"+itoa(clientID)+"/examinees/generate",
			map[string]any{"people": list, "position": "Бухгалтер", "department": "Расчёты"})
		expect(t, r, http.StatusCreated, "")
		var out []int64
		for _, x := range r.body["items"].([]any) {
			out = append(out, int64(x.(map[string]any)["examinee"].(map[string]any)["id"].(float64)))
		}
		return out
	}
	staff := people(own, "Абаев "+tag, "Борисов "+tag, "Волков "+tag)
	a, b, c := staff[0], staff[1], staff[2]
	foreignPerson := people(other, "Чужой "+tag)[0]

	project := id(mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Проект"}))
	topic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"name": "Назначения " + tag}))
	id(adm.do(http.MethodPost, "/questions", map[string]any{
		"topic_id": topic, "type": "single", "text": "Вопрос " + tag,
		"options": []map[string]any{{"text": "Да", "is_correct": true}, {"text": "Нет", "is_correct": false}},
	}))
	testBody := map[string]any{
		"project_id": project, "name": "Тестирование", "name_kk": nil, "lang_ru": true, "lang_kk": false,
		"software_version_id": nil, "time_limit_sec": 3600, "pass_mode": "percent", "pass_score": 70,
		"max_attempts": 3, "shuffle_questions": true, "shuffle_options": true, "result_visibility": "summary",
		"issue_certificate": false, "rules": []any{map[string]any{"topic_id": topic, "include_subtopics": true, "question_count": 1}},
	}
	testID := id(mgr.do(http.MethodPost, "/tests", testBody))
	testPath := "/tests/" + itoa(testID)

	later := func(days int) string {
		loc, err := time.LoadLocation("Asia/Almaty")
		if err != nil {
			t.Fatal(err)
		}
		return time.Now().In(loc).AddDate(0, 0, days).Format("2006-01-02T15:04")
	}
	body := func(access string, ids ...int64) map[string]any {
		return map[string]any{
			"test_id": testID, "examinee_ids": ids, "ends_at": later(7), "time_zone": "Asia/Almaty",
			"access_method": access, "training_group": " Группа 1 ", "comment": nil,
		}
	}
	assign := func(who *client, access string, ids ...int64) resp {
		return who.do(http.MethodPost, "/assignments", body(access, ids...))
	}
	items := func(r resp, key string) []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, x := range r.body[key].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	num := func(m map[string]any) int64 { return int64(m["id"].(float64)) }
	linkOf := func(m map[string]any) string {
		link, _ := m["link"].(map[string]any)
		if link == nil {
			return ""
		}
		u, _ := link["url"].(string)
		return u
	}
	get := func(assignmentID int64) map[string]any {
		t.Helper()
		r := mgr.do(http.MethodGet, "/assignments?test_id="+itoa(testID)+"&limit=200", nil)
		expect(t, r, http.StatusOK, "")
		for _, x := range items(r, "items") {
			if num(x) == assignmentID {
				return x
			}
		}
		t.Fatalf("нет назначения %d: %v", assignmentID, r.body)
		return nil
	}
	bulk := func(path string, ids ...int64) resp {
		return mgr.do(http.MethodPost, "/assignments/"+path, map[string]any{"assignment_ids": ids})
	}
	extend := func(days int, ids ...int64) resp {
		return mgr.do(http.MethodPost, "/assignments/extend",
			map[string]any{"assignment_ids": ids, "ends_at": later(days), "time_zone": "Asia/Almaty"})
	}
	rejected := func(r resp, code string) {
		t.Helper()
		expect(t, r, http.StatusConflict, "assignments_rejected")
		got := r.body["details"].(map[string]any)["items"].([]any)[0].(map[string]any)["code"]
		if got != code {
			t.Fatalf("причина %v, ожидалась %s", got, code)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Попытки появятся на этапе 4, пока они заводятся напрямую в базе.
	finish := func(assignmentID int64, number int, passed bool) {
		t.Helper()
		exec(`INSERT INTO attempts (assignment_id, number, lang, status, started_at, deadline_at, finished_at, finish_reason,
			score, max_score, percent, passed) VALUES ($1, $2, 'ru', 'finished', now(), now() + interval '1 hour', now(), 'user', 1, 1, 100, $3)`,
			assignmentID, number, passed)
	}

	// Черновик не назначается.
	expect(t, assign(mgr, "link", a), http.StatusConflict, "test_not_published")
	expect(t, mgr.do(http.MethodPost, testPath+"/publish", nil), http.StatusOK, "")

	// Чужие: тестирование не видно, сотрудник другого клиента не назначается и прямым запросом.
	expect(t, assign(stranger, "link", a), http.StatusNotFound, "not_found")
	expect(t, stranger.do(http.MethodGet, testPath+"/assignment-form", nil), http.StatusNotFound, "not_found")
	expect(t, assign(mgr, "link", a, foreignPerson), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, assign(adm, "link", foreignPerson), http.StatusUnprocessableEntity, "validation_failed")

	form := mgr.do(http.MethodGet, testPath+"/assignment-form", nil)
	expect(t, form, http.StatusOK, "")
	if form.body["time_zone"] != "Asia/Almaty" || len(form.body["examinees"].([]any)) != 3 || form.body["max_attempts"] != float64(3) {
		t.Fatalf("форма назначения: %v", form.body)
	}

	// По ссылке: попытка одна, ссылка видна сразу и потом; должность скопирована.
	r := assign(mgr, "link", a, b)
	expect(t, r, http.StatusCreated, "")
	created := items(r, "created")
	if len(created) != 2 || len(items(r, "skipped")) != 0 {
		t.Fatalf("назначено: %v", r.body)
	}
	first, second := num(created[0]), num(created[1])
	url := linkOf(created[0])
	if !strings.HasPrefix(url, e.srv.URL+"/link#") || url == linkOf(created[1]) || created[0]["max_attempts"] != float64(1) ||
		created[0]["status"] != "not_started" || created[0]["position"] != "Бухгалтер" || created[0]["training_group"] != "Группа 1" {
		t.Fatalf("назначение по ссылке: %v", created[0])
	}
	if linkOf(get(first)) != url {
		t.Fatal("ссылку нельзя посмотреть повторно")
	}
	var matching int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM access_links WHERE assignment_id = $1 AND token_hash = sha256(convert_to(token, 'UTF8'))`,
		first).Scan(&matching); err != nil || matching != 1 {
		t.Fatalf("хеш не от токена: %d %v", matching, err)
	}
	// Назначавшееся тестирование не меняется (FR-T-14).
	update := map[string]any{}
	for k, v := range testBody {
		if k != "project_id" {
			update[k] = v
		}
	}
	expect(t, mgr.do(http.MethodPut, testPath, update), http.StatusConflict, "test_assigned")

	// Повтор и заблокированный пропускаются (решение 92).
	exec(`UPDATE examinees SET is_active = false WHERE id = $1`, c)
	r = assign(mgr, "password", a, c)
	expect(t, r, http.StatusCreated, "")
	skipped := items(r, "skipped")
	if len(items(r, "created")) != 0 || len(skipped) != 2 || skipped[0]["reason"] != "already_assigned" || skipped[1]["reason"] != "blocked" {
		t.Fatalf("пропущенные: %v", r.body)
	}
	exec(`UPDATE examinees SET is_active = true WHERE id = $1`, c)
	r = assign(mgr, "password", c)
	expect(t, r, http.StatusCreated, "")
	third := num(items(r, "created")[0])
	if x := items(r, "created")[0]; x["max_attempts"] != float64(3) || x["link"] != nil {
		t.Fatalf("по паролю: %v", x)
	}

	// Замена и отзыв ссылки: прежняя стирается, число попыток не растёт.
	r = mgr.do(http.MethodPost, "/assignments/"+itoa(first)+"/link", nil)
	expect(t, r, http.StatusOK, "")
	if linkOf(r.body) == "" || linkOf(r.body) == url || r.body["extra_attempts"] != float64(0) {
		t.Fatalf("новая ссылка: %v", r.body)
	}
	r = mgr.do(http.MethodDelete, "/assignments/"+itoa(first)+"/link", nil)
	expect(t, r, http.StatusOK, "")
	if r.body["link"] != nil {
		t.Fatalf("отозванная ссылка: %v", r.body)
	}
	var kept int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM access_links WHERE assignment_id = $1 AND token IS NOT NULL`, first).
		Scan(&kept); err != nil || kept != 0 {
		t.Fatalf("токены отозванных ссылок: %d %v", kept, err)
	}
	expect(t, mgr.do(http.MethodPost, "/assignments/"+itoa(first)+"/link", nil), http.StatusOK, "")
	rejected(mgr.do(http.MethodPost, "/assignments/"+itoa(third)+"/link", nil), "not_link")
	expect(t, stranger.do(http.MethodPost, "/assignments/"+itoa(first)+"/link", nil), http.StatusNotFound, "not_found")
	rejected(stranger.do(http.MethodPost, "/assignments/revoke", map[string]any{"assignment_ids": []int64{first}}), "not_found")
	if r = stranger.do(http.MethodGet, "/assignments?test_id="+itoa(testID), nil); r.body["total"] != float64(0) {
		t.Fatalf("чужие назначения видны: %v", r.body)
	}

	// Продление (FR-AS-7): только позже прежнего, целиком или никак.
	rejected(extend(3, first, second), "ends_not_later")
	r = extend(10, first, second)
	expect(t, r, http.StatusOK, "")
	var logged int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'assignment.extend' AND entity_id = ANY($1)`,
		[]int64{first, second}).Scan(&logged); err != nil || logged != 2 {
		t.Fatalf("журнал продления: %d %v", logged, err)
	}

	// Идущая попытка получает новое окончание: min(старт + лимит, срок).
	exec(`UPDATE assignments SET ends_at = now() + interval '10 minutes' WHERE id = $1`, third)
	exec(`INSERT INTO attempts (assignment_id, number, lang, started_at, deadline_at) VALUES ($1, 1, 'ru', now(), now() + interval '10 minutes')`, third)
	if get(third)["status"] != "in_progress" {
		t.Fatalf("идущая попытка: %v", get(third))
	}
	expect(t, extend(10, third), http.StatusOK, "")
	var minutes float64
	if err := e.pool.QueryRow(ctx, `SELECT extract(epoch FROM deadline_at - started_at) / 60 FROM attempts WHERE assignment_id = $1`,
		third).Scan(&minutes); err != nil || minutes != 60 {
		t.Fatalf("окончание попытки: %v %v", minutes, err)
	}
	rejected(bulk("extra-attempt", third), "attempts_left")

	// Статусы по попыткам (FR-AS-5) и дополнительная попытка (FR-AS-6).
	rejected(bulk("extra-attempt", second), "attempts_left")
	finish(second, 1, false)
	if x := get(second); x["status"] != "failed" || x["used_attempts"] != float64(1) {
		t.Fatalf("не сдал: %v", x)
	}
	rejected(bulk("revoke", second), "finished")
	r = bulk("extra-attempt", second)
	expect(t, r, http.StatusOK, "")
	if x := items(r, "items")[0]; x["extra_attempts"] != float64(1) || linkOf(x) == "" || x["status"] != "failed" {
		t.Fatalf("дополнительная попытка: %v", x)
	}
	finish(second, 2, true)
	if get(second)["status"] != "passed" {
		t.Fatalf("сдал: %v", get(second))
	}
	exec(`UPDATE attempts SET annulled_at = now(), annulled_by = (SELECT id FROM users LIMIT 1), annul_reason = 'проверка' WHERE assignment_id = $1`, second)
	if get(second)["status"] != "annulled" {
		t.Fatalf("аннулирован: %v", get(second))
	}

	// Отзыв: ссылка пропадает, повтор ничего не меняет, продлить нельзя.
	for range 2 {
		r = bulk("revoke", first)
		expect(t, r, http.StatusOK, "")
		if x := items(r, "items")[0]; x["status"] != "revoked" || x["link"] != nil {
			t.Fatalf("отзыв: %v", x)
		}
	}
	rejected(extend(20, first), "revoked")

	// Просроченное можно назначить заново; тогда прежнее уже не продлить (решение 92).
	r = assign(mgr, "link", a)
	expect(t, r, http.StatusCreated, "")
	again := num(items(r, "created")[0])
	exec(`UPDATE assignments SET ends_at = now() - interval '1 minute' WHERE id = $1`, again)
	if get(again)["status"] != "expired" {
		t.Fatalf("просрочено: %v", get(again))
	}
	rejected(mgr.do(http.MethodPost, "/assignments/"+itoa(again)+"/link", nil), "expired")
	r = assign(mgr, "link", a)
	expect(t, r, http.StatusCreated, "")
	if len(items(r, "created")) != 1 {
		t.Fatalf("повторное назначение после срока: %v", r.body)
	}
	newest := num(items(r, "created")[0])
	rejected(extend(20, again), "assigned_again")

	// Фильтры списка и учебные группы в форме.
	r = mgr.do(http.MethodGet, "/assignments?test_id="+itoa(testID)+"&status=revoked", nil)
	expect(t, r, http.StatusOK, "")
	if r.body["total"] != float64(1) {
		t.Fatalf("фильтр статуса: %v", r.body)
	}
	r = mgr.do(http.MethodGet, "/assignments?test_id="+itoa(testID)+"&q="+strings.ToLower("Борисов"), nil)
	if r.body["total"] != float64(1) {
		t.Fatalf("поиск: %v", r.body)
	}
	form = mgr.do(http.MethodGet, testPath+"/assignment-form", nil)
	if groups := form.body["training_groups"].([]any); len(groups) != 1 || groups[0] != "Группа 1" {
		t.Fatalf("учебные группы: %v", form.body)
	}

	// Архивный проект: новых назначений, ссылок и продления нет, отзыв есть (решения 78, 81).
	expect(t, adm.do(http.MethodPut, "/projects/"+itoa(project), map[string]any{"name": "Проект", "is_active": false}), http.StatusOK, "")
	expect(t, assign(mgr, "link", b), http.StatusConflict, "project_archived")
	rejected(extend(30, newest), "project_archived")
	rejected(mgr.do(http.MethodPost, "/assignments/"+itoa(newest)+"/link", nil), "project_archived")
	expect(t, bulk("revoke", newest), http.StatusOK, "")
}
