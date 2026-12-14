//go:build integration

// Интеграционные тесты тестирований (FR-T-1, FR-T-2, FR-T-4, FR-T-14…16, FR-OWN-2, FR-ROLE-2,
// решения 78, 83, 84).
package httpapi

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

func TestTestings(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "tso"+tag, "Свой тестирований "+tag)
	foreign := newClient(t, adm, "tsf"+tag, "Чужой тестирований "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	project := id(mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Проект"}))
	foreignProject := id(adm.do(http.MethodPost, "/projects", map[string]any{"client_id": foreign, "name": "Чужой"}))

	// Темы: библиотека с подтемой, своя и чужая клиентские.
	topic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"name": "Отпуска " + tag}))
	child := id(mgr.do(http.MethodPost, "/topics", map[string]any{"name": "Расчёт " + tag, "parent_id": topic}))
	ownTopic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Своя " + tag}))
	foreignTopic := id(adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": foreign, "name": "Чужая " + tag}))
	question := func(topicID int64, ru, kk bool, extra map[string]any) int64 {
		option := func(r, k string, correct bool) map[string]any {
			o := map[string]any{"is_correct": correct}
			if ru {
				o["text"] = r
			}
			if kk {
				o["text_kk"] = k
			}
			return o
		}
		b := map[string]any{"topic_id": topicID, "type": "single", "options": []map[string]any{
			option("Да", "Иә", true), option("Нет", "Жоқ", false),
		}}
		if ru {
			b["text"] = "Вопрос " + unique()
		}
		if kk {
			b["text_kk"] = "Сұрақ " + unique()
		}
		maps.Copy(b, extra)
		return id(mgr.do(http.MethodPost, "/questions", b))
	}
	// В теме: 2 только по-русски; в подтеме: 2 на обоих, 1 только по-казахски; в своей: 1 по-русски.
	question(topic, true, false, nil)
	question(topic, true, false, nil)
	question(child, true, true, nil)
	excluded := question(child, true, true, nil)
	question(child, false, true, nil)
	question(ownTopic, true, false, nil)

	rule := func(topicID int64, subtopics bool, n int) map[string]any {
		return map[string]any{"topic_id": topicID, "include_subtopics": subtopics, "question_count": n}
	}
	body := func(change map[string]any, rules ...map[string]any) map[string]any {
		if rules == nil {
			rules = []map[string]any{}
		}
		b := map[string]any{
			"project_id": project, "name": " Отпуска ", "name_kk": nil, "lang_ru": true, "lang_kk": false,
			"software_version_id": nil, "time_limit_sec": 1800, "pass_mode": "percent", "pass_score": 70,
			"max_attempts": 2, "shuffle_questions": true, "shuffle_options": true, "result_visibility": "summary",
			"issue_certificate": false, "rules": rules,
		}
		maps.Copy(b, change)
		return b
	}
	preview := func(c *client, projectID int64, version any, rules ...map[string]any) resp {
		return c.do(http.MethodPost, "/tests/preview", map[string]any{
			"project_id": projectID, "software_version_id": version, "rules": rules,
		})
	}
	counts := func(r resp, ru, kk float64) {
		t.Helper()
		expect(t, r, http.StatusOK, "")
		if r.body["ru"] != ru || r.body["kk"] != kk {
			t.Fatalf("подсчёт: %v, ждали ru=%v kk=%v", r.body, ru, kk)
		}
	}

	// Подсчёт по языкам: с подтемами и без, правило по подтеме добавляет потребность (FR-T-16).
	counts(preview(mgr, project, nil, rule(topic, true, 0)), 4, 3)
	counts(preview(mgr, project, nil, rule(topic, false, 0)), 2, 0)
	r := preview(mgr, project, nil, rule(topic, true, 2), rule(child, true, 2), rule(ownTopic, false, 1))
	counts(r, 5, 3)
	rules := r.body["rules"].([]any)
	if rules[0].(map[string]any)["needed"] != float64(4) || rules[1].(map[string]any)["ru"] != float64(2) ||
		r.body["total_needed"] != float64(5) || r.body["reserve_ratio"] != 1.5 {
		t.Fatalf("правила: %v", r.body)
	}

	// Нехватка: по отдельности вопросов хватает, а вместе с подтемой — нет (FR-T-4, FR-T-5).
	r = mgr.do(http.MethodPost, "/tests", body(nil, rule(topic, true, 3), rule(child, true, 2)))
	expect(t, r, http.StatusUnprocessableEntity, "not_enough_questions")
	short := r.body["details"].(map[string]any)["shortages"].([]any)
	first := short[0].(map[string]any)
	if len(short) != 1 || first["needed"] != float64(5) || first["available"] != float64(4) || first["lang"] != "ru" {
		t.Fatalf("нехватка: %v", short)
	}
	// Отмечен язык без вопросов (FR-T-16).
	expect(t, mgr.do(http.MethodPost, "/tests", body(map[string]any{"lang_kk": true}, rule(topic, false, 1))),
		http.StatusUnprocessableEntity, "not_enough_questions")

	// Создание: только казахское название и оба языка там, где вопросов хватает.
	r = mgr.do(http.MethodPost, "/tests", body(map[string]any{"name": nil, "name_kk": "Демалыс", "lang_kk": true},
		rule(child, true, 2)))
	kkTest := id(r)
	if r.body["name"] != nil || r.body["status"] != "draft" || r.body["question_count"] != float64(2) {
		t.Fatalf("тестирование: %v", r.body)
	}
	r = mgr.do(http.MethodPost, "/tests", body(nil, rule(topic, true, 2), rule(ownTopic, false, 1)))
	testID := id(r)
	path := "/tests/" + itoa(testID)
	if r.body["name"] != "Отпуска" || len(r.body["rules"].([]any)) != 2 || r.body["time_limit_sec"] != float64(1800) {
		t.Fatalf("тестирование: %v", r.body)
	}

	// Проверки полей и тем: чужая тема не видна менеджеру и недопустима администратору (FR-OWN-2).
	for _, bad := range []map[string]any{
		body(map[string]any{"name": " "}, rule(topic, true, 1)),
		body(map[string]any{"lang_ru": false}, rule(topic, true, 1)),
		body(nil),
		body(nil, rule(topic, true, 1), rule(topic, true, 1)),
		body(nil, rule(foreignTopic, true, 1)),
		body(map[string]any{"software_version_id": 999999999}, rule(topic, true, 1)),
	} {
		expect(t, mgr.do(http.MethodPost, "/tests", bad), http.StatusUnprocessableEntity, "validation_failed")
	}
	r = adm.do(http.MethodPost, "/tests", body(nil, rule(foreignTopic, true, 1)))
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	if r.body["details"].(map[string]any)["fields"].(map[string]any)["rules.0.topic_id"] != "foreign_owner" {
		t.Fatalf("чужая тема: %v", r.body)
	}

	// Область видимости: чужой проект и чужое тестирование «не найдены».
	foreignTest := id(adm.do(http.MethodPost, "/tests", body(map[string]any{"project_id": foreignProject}, rule(topic, true, 1))))
	fPath := "/tests/" + itoa(foreignTest)
	update := body(nil, rule(topic, true, 1))
	delete(update, "project_id")
	for _, r := range []resp{
		mgr.do(http.MethodPost, "/tests", body(map[string]any{"project_id": foreignProject}, rule(topic, true, 1))),
		preview(mgr, foreignProject, nil, rule(topic, true, 1)),
		mgr.do(http.MethodGet, fPath, nil),
		mgr.do(http.MethodPut, fPath, update),
	} {
		expect(t, r, http.StatusNotFound, "not_found")
	}
	r = mgr.do(http.MethodGet, "/tests", nil)
	expect(t, r, http.StatusOK, "")
	if r.body["total"] != float64(2) {
		t.Fatalf("менеджер видит: %v", r.body)
	}
	if got := mgr.do(http.MethodGet, "/tests?project_id="+itoa(foreignProject), nil); got.body["total"] != float64(0) {
		t.Fatalf("чужой проект: %v", got.body)
	}

	// Версия ПО: вопросы другой версии и другого ПО не считаются, без ПО — считаются (FR-T-15).
	sw := id(mgr.do(http.MethodPost, "/software", map[string]any{"name": "ПО тестирований " + tag, "short_name": "ПТ" + tag}))
	version := func(minor int) int64 {
		return id(mgr.do(http.MethodPost, "/software/"+itoa(sw)+"/versions", map[string]any{"major": 3, "minor": minor}))
	}
	v1, v2 := version(1), version(2)
	question(ownTopic, true, false, map[string]any{"software_id": sw, "version_from_id": v2})
	counts(preview(mgr, project, nil, rule(ownTopic, false, 0)), 2, 0)
	counts(preview(mgr, project, v1, rule(ownTopic, false, 0)), 1, 0)
	counts(preview(mgr, project, v2, rule(ownTopic, false, 0)), 2, 0)

	// Отключённые для клиента и выключенные вопросы не считаются (FR-Q-10), у другого клиента — да.
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO client_question_exclusions (client_id, question_id, excluded_by)
		SELECT $1, $2, id FROM users LIMIT 1`, own, excluded); err != nil {
		t.Fatal(err)
	}
	counts(preview(mgr, project, nil, rule(child, true, 0)), 1, 2)
	counts(preview(adm, foreignProject, nil, rule(child, true, 0)), 2, 3)
	// Сохранённое тестирование видит, что вопросов стало не хватать.
	r = mgr.do(http.MethodGet, "/tests/"+itoa(kkTest), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["pool"].(map[string]any)["ru"] != float64(1) {
		t.Fatalf("подсчёт после отключения: %v", r.body["pool"])
	}

	// Правка неназначенного: правила заменяются; после назначения — test_assigned (FR-T-14).
	update["name"] = "Отпуска 2"
	r = mgr.do(http.MethodPut, path, update)
	expect(t, r, http.StatusOK, "")
	if r.body["name"] != "Отпуска 2" || len(r.body["rules"].([]any)) != 1 {
		t.Fatalf("после правки: %v", r.body)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE tests SET first_assigned_at = now() WHERE id = $1`, testID); err != nil {
		t.Fatal(err)
	}
	expect(t, mgr.do(http.MethodPut, path, update), http.StatusConflict, "test_assigned")

	// Архивная ветка тем в правилах не принимается и вопросов не даёт (решение 72).
	expect(t, mgr.do(http.MethodPut, "/topics/"+itoa(topic), map[string]any{"parent_id": nil, "name": "Отпуска " + tag, "is_active": false}),
		http.StatusOK, "")
	expect(t, mgr.do(http.MethodPost, "/tests", body(nil, rule(child, true, 1))), http.StatusUnprocessableEntity, "validation_failed")
	r = mgr.do(http.MethodGet, "/tests/"+itoa(kkTest), nil)
	if r.body["rules"].([]any)[0].(map[string]any)["topic_active"] != false || r.body["pool"].(map[string]any)["ru"] != float64(0) {
		t.Fatalf("архивная ветка: %v", r.body)
	}

	// Связи не дают удалить тему и проект.
	expect(t, mgr.do(http.MethodDelete, "/topics/"+itoa(child), nil), http.StatusConflict, "topic_in_use")
	expect(t, mgr.do(http.MethodDelete, "/projects/"+itoa(project), nil), http.StatusConflict, "project_in_use")

	// В архивном проекте тестирования не создают (решение 78).
	expect(t, mgr.do(http.MethodPut, "/projects/"+itoa(project), map[string]any{"name": "Проект", "is_active": false}),
		http.StatusOK, "")
	expect(t, mgr.do(http.MethodPost, "/tests", body(nil, rule(ownTopic, false, 1))), http.StatusConflict, "project_archived")
}

// Выбор тестирования в фильтре назначений: поиск по названию на обоих языках и отбор по
// клиенту; менеджеру другого клиента отбор по чужому клиенту ничего не открывает (FR-ROLE-2).
func TestTestListSearch(t *testing.T) {
	w := newAttemptWorld(t, 1)
	var clientA int64
	if err := w.e.pool.QueryRow(context.Background(), `SELECT client_id FROM projects WHERE id = $1`, w.project).Scan(&clientA); err != nil {
		t.Fatal(err)
	}
	first := w.test("Кадры "+w.tag, "summary")
	second := w.test("Отпуска "+w.tag, "summary")
	w.exec(`UPDATE tests SET name_kk = $2 WHERE id = $1`, second, "Демалыс "+w.tag)
	clientB := newClient(t, w.adm, "tls"+w.tag, "Другой "+w.tag)

	found := func(c *client, query url.Values) []int64 {
		t.Helper()
		r := c.do(http.MethodGet, "/tests?"+query.Encode(), nil)
		expect(t, r, http.StatusOK, "")
		var ids []int64
		for _, x := range r.body["items"].([]any) {
			ids = append(ids, int64(x.(map[string]any)["id"].(float64)))
		}
		return ids
	}
	for _, c := range []struct {
		query url.Values
		want  []int64
	}{
		{url.Values{"q": {"кадры " + w.tag}}, []int64{first}},
		{url.Values{"q": {"демалыс " + w.tag}}, []int64{second}},
		{url.Values{"q": {w.tag}, "client_id": {itoa(clientA)}}, []int64{first, second}},
		{url.Values{"q": {w.tag}, "client_id": {itoa(clientB)}}, nil},
		{url.Values{"q": {"%"}, "client_id": {itoa(clientA)}}, nil},
	} {
		if got := found(w.adm, c.query); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, ждём %v", c.query, got, c.want)
		}
	}
	other := w.e.staff(w.adm, []string{"manager"}, []int64{clientB})
	if got := found(other, url.Values{"client_id": {itoa(clientA)}}); len(got) != 0 {
		t.Errorf("менеджер другого клиента: %v", got)
	}
}
