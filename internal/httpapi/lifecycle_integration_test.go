//go:build integration

// Интеграционные тесты статусов тестирования, копии и удаления (FR-T-12…14, FR-OWN-3,
// решение 90) и отключения вопросов для клиента (FR-Q-10).
package httpapi

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"testing"
)

func TestTestingLifecycle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "lco"+tag, "Свой статусов "+tag)
	foreign := newClient(t, adm, "lcf"+tag, "Чужой статусов "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	project := id(mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Проект"}))
	second := id(mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Второй"}))
	foreignProject := id(adm.do(http.MethodPost, "/projects", map[string]any{"client_id": foreign, "name": "Чужой"}))
	library := id(mgr.do(http.MethodPost, "/topics", map[string]any{"name": "Кадры " + tag}))
	ownTopic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Своя " + tag}))
	foreignTopic := id(adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": foreign, "name": "Чужая " + tag}))
	content := func(topicID int64) map[string]any {
		return map[string]any{"topic_id": topicID, "type": "single", "text": "Вопрос " + unique(), "options": []map[string]any{
			{"text": "Да", "is_correct": true}, {"text": "Нет", "is_correct": false},
		}}
	}
	question := func(topicID int64) int64 { return id(adm.do(http.MethodPost, "/questions", content(topicID))) }
	q1, q2 := question(library), question(library)
	question(library)
	ownQ := question(ownTopic)
	foreignQ := question(foreignTopic)

	rule := func(topicID int64, n int) map[string]any {
		return map[string]any{"topic_id": topicID, "include_subtopics": true, "question_count": n}
	}
	create := func(projectID int64, name string, rules ...map[string]any) int64 {
		return id(adm.do(http.MethodPost, "/tests", map[string]any{
			"project_id": projectID, "name": name, "name_kk": nil, "lang_ru": true, "lang_kk": false,
			"software_version_id": nil, "time_limit_sec": nil, "pass_mode": "percent", "pass_score": 70,
			"max_attempts": 1, "shuffle_questions": true, "shuffle_options": true, "result_visibility": "summary",
			"issue_certificate": false, "rules": rules,
		}))
	}
	act := func(c *client, testID int64, action string) resp {
		return c.do(http.MethodPost, "/tests/"+itoa(testID)+"/"+action, nil)
	}
	status := func(r resp, want string) {
		t.Helper()
		expect(t, r, http.StatusOK, "")
		if r.body["status"] != want {
			t.Fatalf("статус %v, ждали %s", r.body["status"], want)
		}
	}
	assign := func(testID int64) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, `UPDATE tests SET first_assigned_at = now() WHERE id = $1`, testID); err != nil {
			t.Fatal(err)
		}
	}
	setActive := func(questionID, topicID int64, active bool) {
		t.Helper()
		b := content(topicID)
		maps.Copy(b, map[string]any{"is_active": active, "weight": 1, "image_ids": []int64{}})
		expect(t, adm.do(http.MethodPut, "/questions/"+itoa(questionID), b), http.StatusOK, "")
	}

	main := create(project, "Кадры", rule(library, 3), rule(ownTopic, 1))

	// Черновик ↔ опубликовано; повтор ничего не меняет.
	status(act(mgr, main, "publish"), "published")
	status(act(mgr, main, "publish"), "published")
	status(act(mgr, main, "unpublish"), "draft")
	// Публикация проверяет вопросы заново (FR-T-4).
	setActive(q1, library, false)
	expect(t, act(mgr, main, "publish"), http.StatusUnprocessableEntity, "not_enough_questions")
	setActive(q1, library, true)
	status(act(mgr, main, "publish"), "published")

	// Архив и возврат без назначений — в черновик (решение 90).
	status(act(mgr, main, "archive"), "archived")
	status(act(mgr, main, "archive"), "archived")
	expect(t, act(mgr, main, "publish"), http.StatusConflict, "test_archived")
	expect(t, act(mgr, main, "unpublish"), http.StatusConflict, "test_archived")
	list := func(statusFilter string) float64 {
		t.Helper()
		r := mgr.do(http.MethodGet, "/tests?project_id="+itoa(project)+"&status="+statusFilter, nil)
		expect(t, r, http.StatusOK, "")
		return r.body["total"].(float64)
	}
	if list("current") != 0 || list("archived") != 1 {
		t.Fatal("архивное не должно быть среди действующих")
	}
	status(act(mgr, main, "restore"), "draft")
	status(act(mgr, main, "restore"), "draft")

	// Копия: свой проект — всегда, чужой клиент — только без материала клиента (FR-T-13, FR-OWN-3).
	copyTo := func(c *client, testID, projectID int64) resp {
		return c.do(http.MethodPost, "/tests/"+itoa(testID)+"/copy", map[string]any{"project_id": projectID})
	}
	r := copyTo(mgr, main, second)
	copied := id(r)
	if r.body["status"] != "draft" || r.body["name"] != "Кадры (копия)" || r.body["project_id"] != float64(second) ||
		len(r.body["rules"].([]any)) != 2 {
		t.Fatalf("копия: %v", r.body)
	}
	expect(t, copyTo(adm, main, foreignProject), http.StatusConflict, "test_client_material")
	libraryOnly := create(project, "Только библиотека", rule(library, 2))
	r = copyTo(adm, libraryOnly, foreignProject)
	foreignTest := id(r)
	if r.body["client_id"] != float64(foreign) {
		t.Fatalf("копия чужому клиенту: %v", r.body)
	}
	expect(t, copyTo(mgr, libraryOnly, foreignProject), http.StatusNotFound, "not_found")
	for _, r := range []resp{
		act(mgr, foreignTest, "publish"), act(mgr, foreignTest, "archive"), copyTo(mgr, foreignTest, project),
		mgr.do(http.MethodDelete, "/tests/"+itoa(foreignTest), nil),
	} {
		expect(t, r, http.StatusNotFound, "not_found")
	}

	// Удалить можно только ни разу не назначенное — и черновик, и опубликованное.
	status(act(mgr, copied, "publish"), "published")
	expect(t, mgr.do(http.MethodDelete, "/tests/"+itoa(copied), nil), http.StatusNoContent, "")
	expect(t, mgr.do(http.MethodGet, "/tests/"+itoa(copied), nil), http.StatusNotFound, "not_found")

	// Назначенное: без правки, черновика и удаления; из архива возвращается опубликованным.
	status(act(mgr, main, "publish"), "published")
	assign(main)
	expect(t, act(mgr, main, "unpublish"), http.StatusConflict, "test_assigned")
	expect(t, mgr.do(http.MethodDelete, "/tests/"+itoa(main), nil), http.StatusConflict, "test_assigned")
	status(act(mgr, main, "archive"), "archived")
	status(act(mgr, main, "restore"), "published")

	// Предупреждение перед отключением (FR-Q-10): вопросов впритык на оба опубликованных.
	status(act(adm, foreignTest, "publish"), "published")
	impact := func(c *client, clientID int64, ids ...int64) resp {
		b := map[string]any{"question_ids": ids}
		if clientID != 0 {
			b["client_id"] = clientID
		}
		return c.do(http.MethodPost, "/questions/disable-impact", b)
	}
	affected := func(r resp) []int64 {
		t.Helper()
		expect(t, r, http.StatusOK, "")
		var out []int64
		for _, x := range r.body["tests"].([]any) {
			out = append(out, int64(x.(map[string]any)["id"].(float64)))
		}
		return out
	}
	// Одного из трёх: main берёт все три, копии у чужого клиента хватает двух.
	if got := affected(impact(mgr, 0, q1)); !slices.Equal(got, []int64{main}) {
		t.Fatalf("затронуты: %v", got)
	}
	r = impact(mgr, 0, q1, q2)
	if got := affected(r); !slices.Equal(got, []int64{main}) || r.body["other_tests"] != float64(1) {
		t.Fatalf("чужие только считаются: %v", r.body)
	}
	if got := affected(impact(adm, foreign, q1, q2)); !slices.Equal(got, []int64{foreignTest}) {
		t.Fatalf("только для клиента: %v", got)
	}
	expect(t, impact(mgr, foreign, q1), http.StatusNotFound, "not_found")
	expect(t, impact(mgr, 0, foreignQ), http.StatusNotFound, "not_found")

	// Отключение для клиента: список, фильтр, повтор, журнал.
	clientQuestions := func(c *client, clientID int64, query string) resp {
		return c.do(http.MethodGet, "/clients/"+itoa(clientID)+"/questions"+query, nil)
	}
	exclusion := func(c *client, method string, clientID, questionID int64) resp {
		return c.do(method, "/clients/"+itoa(clientID)+"/questions/"+itoa(questionID)+"/exclusion", nil)
	}
	inTopic := func(topicID int64, excluded string) float64 {
		t.Helper()
		query := "?topic_id=" + itoa(topicID)
		if excluded != "" {
			query += "&excluded=" + excluded
		}
		r := clientQuestions(mgr, own, query)
		expect(t, r, http.StatusOK, "")
		return r.body["total"].(float64)
	}
	expect(t, exclusion(mgr, http.MethodPut, own, q1), http.StatusNoContent, "")
	expect(t, exclusion(mgr, http.MethodPut, own, q1), http.StatusNoContent, "")
	if inTopic(library, "true") != 1 || inTopic(library, "false") != 2 || inTopic(library, "") != 3 ||
		inTopic(ownTopic, "") != 1 || inTopic(foreignTopic, "") != 0 {
		t.Fatal("список вопросов клиента")
	}
	r = clientQuestions(mgr, own, "?topic_id="+itoa(library)+"&excluded=true")
	if r.body["items"].([]any)[0].(map[string]any)["excluded"] != true {
		t.Fatalf("признак: %v", r.body)
	}
	// Тестированию уже не хватает — повторное отключение того же ничего не меняет.
	if got := affected(impact(mgr, own, q1)); len(got) != 0 {
		t.Fatalf("уже не хватает: %v", got)
	}
	expect(t, exclusion(mgr, http.MethodDelete, own, q1), http.StatusNoContent, "")
	expect(t, exclusion(mgr, http.MethodDelete, own, q1), http.StatusNoContent, "")
	for _, r := range []resp{
		clientQuestions(mgr, foreign, ""), exclusion(mgr, http.MethodPut, foreign, q1),
		exclusion(mgr, http.MethodPut, own, foreignQ), exclusion(adm, http.MethodPut, own, foreignQ),
		exclusion(adm, http.MethodPut, foreign, ownQ),
	} {
		expect(t, r, http.StatusNotFound, "not_found")
	}

	// Каждое изменение статуса вопроса — в журнале (FR-Q-10); правки содержимого — история вопроса,
	// её проверяет TestQuestionHistory.
	expect(t, adm.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "deactivate", "ids": []int64{q1, q2}}),
		http.StatusOK, "")
	setActive(q1, library, true)
	var actions []string
	if err := e.pool.QueryRow(ctx, `SELECT array_agg(action ORDER BY id) FROM audit_log WHERE entity = 'question' AND entity_id = $1
		AND action NOT IN ('question.create', 'question.update', 'question.delete')`,
		q1).Scan(&actions); err != nil {
		t.Fatal(err)
	}
	want := []string{"question.deactivate", "question.activate", "question.exclude", "question.include",
		"question.deactivate", "question.activate"}
	if !slices.Equal(actions, want) {
		t.Fatalf("журнал: %v", actions)
	}

	// В архивном проекте не публикуют, из архива не возвращают и копии не заводят.
	status(act(mgr, libraryOnly, "archive"), "archived")
	expect(t, mgr.do(http.MethodPut, "/projects/"+itoa(project), map[string]any{"name": "Проект", "is_active": false}),
		http.StatusOK, "")
	draft := create(second, "Черновик", rule(ownTopic, 1))
	expect(t, act(mgr, libraryOnly, "restore"), http.StatusConflict, "project_archived")
	expect(t, copyTo(mgr, draft, project), http.StatusConflict, "project_archived")
}
