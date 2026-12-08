//go:build integration

// Интеграционные тесты тестирования из набора конкретных вопросов (FR-T-9, решение 91).
package httpapi

import (
	"maps"
	"net/http"
	"slices"
	"testing"
)

func TestTestingFromList(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "qlo"+tag, "Свой набора "+tag)
	foreign := newClient(t, adm, "qlf"+tag, "Чужой набора "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	project := id(mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Проект"}))
	foreignProject := id(adm.do(http.MethodPost, "/projects", map[string]any{"client_id": foreign, "name": "Чужой"}))
	library := id(mgr.do(http.MethodPost, "/topics", map[string]any{"name": "Набор " + tag}))
	ownTopic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Своя " + tag}))
	foreignTopic := id(adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": foreign, "name": "Чужая " + tag}))
	question := func(topicID int64) int64 {
		return id(adm.do(http.MethodPost, "/questions", map[string]any{
			"topic_id": topicID, "type": "single", "text": "Вопрос " + unique(),
			"options": []map[string]any{{"text": "Да", "is_correct": true}, {"text": "Нет", "is_correct": false}},
		}))
	}
	q1, q2, q3 := question(library), question(ownTopic), question(library)
	foreignQ := question(foreignTopic)

	body := func(ids []int64, count any, change ...map[string]any) map[string]any {
		b := map[string]any{
			"project_id": project, "name": "Набор клиента", "name_kk": nil, "lang_ru": true, "lang_kk": false,
			"software_version_id": nil, "time_limit_sec": nil, "pass_mode": "percent", "pass_score": 70,
			"max_attempts": 1, "shuffle_questions": true, "shuffle_options": true, "result_visibility": "summary",
			"issue_certificate": false, "rules": []any{}, "question_source": "list", "question_ids": ids, "list_count": count,
		}
		for _, c := range change {
			maps.Copy(b, c)
		}
		return b
	}
	listed := func(r resp) []int64 {
		t.Helper()
		var out []int64
		for _, x := range r.body["pool"].(map[string]any)["questions"].([]any) {
			out = append(out, int64(x.(map[string]any)["id"].(float64)))
		}
		return out
	}

	// Без числа — весь набор; порядок сохраняется.
	r := mgr.do(http.MethodPost, "/tests", body([]int64{q3, q1, q2}, nil))
	testID := id(r)
	path := "/tests/" + itoa(testID)
	if r.body["question_source"] != "list" || r.body["list_count"] != float64(3) || r.body["question_count"] != float64(3) ||
		!slices.Equal(listed(r), []int64{q3, q1, q2}) {
		t.Fatalf("тестирование из набора: %v", r.body)
	}
	update := body([]int64{q3, q1, q2}, 2)
	delete(update, "project_id")
	r = mgr.do(http.MethodPut, path, update)
	expect(t, r, http.StatusOK, "")
	if r.body["question_count"] != float64(2) {
		t.Fatalf("часть набора: %v", r.body)
	}

	// Проверки состава: чужой материал, несуществующий вопрос, число больше набора, нет языка.
	for _, c := range []struct {
		who  *client
		ids  []int64
		want string
	}{
		{mgr, []int64{foreignQ}, "invalid"},
		{adm, []int64{foreignQ}, "foreign_owner"},
		{mgr, []int64{999999999}, "invalid"},
	} {
		r = c.who.do(http.MethodPost, "/tests", body(c.ids, nil))
		expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
		if r.body["details"].(map[string]any)["fields"].(map[string]any)["question_ids"] != c.want {
			t.Fatalf("набор %v: %v", c.ids, r.body)
		}
	}
	expect(t, mgr.do(http.MethodPost, "/tests", body([]int64{q1}, 2)), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, mgr.do(http.MethodPost, "/tests", body([]int64{q1}, nil, map[string]any{"lang_kk": true})),
		http.StatusUnprocessableEntity, "not_enough_questions")

	// Подсчёт для несохранённого набора и причина, по которой вопрос не выдаётся.
	preview := func(ids ...int64) resp {
		return mgr.do(http.MethodPost, "/tests/preview", map[string]any{
			"project_id": project, "software_version_id": nil, "rules": []any{}, "question_ids": ids,
		})
	}
	expect(t, mgr.do(http.MethodPut, "/clients/"+itoa(own)+"/questions/"+itoa(q1)+"/exclusion", nil), http.StatusNoContent, "")
	r = preview(q1, q2)
	expect(t, r, http.StatusOK, "")
	first := r.body["questions"].([]any)[0].(map[string]any)
	if r.body["ru"] != float64(1) || first["problem"] != "excluded" {
		t.Fatalf("подсчёт набора: %v", r.body)
	}
	expect(t, preview(foreignQ), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, mgr.do(http.MethodDelete, "/clients/"+itoa(own)+"/questions/"+itoa(q1)+"/exclusion", nil), http.StatusNoContent, "")

	// Публикация и предупреждение перед отключением: берутся 2 из 3, одного отключить можно.
	expect(t, mgr.do(http.MethodPost, path+"/publish", nil), http.StatusOK, "")
	impact := func(ids ...int64) int {
		t.Helper()
		r := mgr.do(http.MethodPost, "/questions/disable-impact", map[string]any{"question_ids": ids})
		expect(t, r, http.StatusOK, "")
		return len(r.body["tests"].([]any))
	}
	if impact(q1) != 0 || impact(q1, q2) != 1 {
		t.Fatal("предупреждение по набору")
	}

	// Вопрос из набора не удаляется — ни по одному, ни массово.
	expect(t, adm.do(http.MethodDelete, "/questions/"+itoa(q1), nil), http.StatusConflict, "question_in_test")
	r = adm.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "delete", "ids": []int64{q1}})
	expect(t, r, http.StatusConflict, "bulk_rejected")
	if r.body["details"].(map[string]any)["items"].([]any)[0].(map[string]any)["code"] != "question_in_test" {
		t.Fatalf("массовое удаление: %v", r.body)
	}

	// Копия переносит набор; с материалом клиента — только в его проекты (FR-OWN-3).
	copyTo := func(testID, projectID int64) resp {
		return adm.do(http.MethodPost, "/tests/"+itoa(testID)+"/copy", map[string]any{"project_id": projectID})
	}
	r = copyTo(testID, project)
	expect(t, r, http.StatusCreated, "")
	if r.body["list_count"] != float64(2) || !slices.Equal(listed(r), []int64{q3, q1, q2}) {
		t.Fatalf("копия набора: %v", r.body)
	}
	expect(t, copyTo(testID, foreignProject), http.StatusConflict, "test_client_material")
	libraryOnly := id(adm.do(http.MethodPost, "/tests", body([]int64{q1, q3}, nil)))
	expect(t, copyTo(libraryOnly, foreignProject), http.StatusCreated, "")

	// Переход на правила по темам убирает набор, и вопрос снова можно удалить.
	spare := question(library)
	rulesTest := id(mgr.do(http.MethodPost, "/tests", body([]int64{spare}, nil)))
	toRules := body(nil, nil, map[string]any{
		"question_source": "rules", "rules": []map[string]any{{"topic_id": library, "include_subtopics": true, "question_count": 1}},
	})
	delete(toRules, "project_id")
	delete(toRules, "question_ids")
	r = mgr.do(http.MethodPut, "/tests/"+itoa(rulesTest), toRules)
	expect(t, r, http.StatusOK, "")
	if r.body["question_source"] != "rules" || r.body["list_count"] != nil || len(listed(r)) != 0 {
		t.Fatalf("по темам: %v", r.body)
	}
	expect(t, adm.do(http.MethodDelete, "/questions/"+itoa(spare), nil), http.StatusNoContent, "")
}
