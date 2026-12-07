//go:build integration

// Интеграционные тесты вопросов банка (FR-Q-1…4, FR-Q-7, FR-Q-11, FR-OWN-1, FR-OWN-3, FR-ARC-2).
package httpapi

import (
	"context"
	"maps"
	"net/http"
	"testing"
)

func TestQuestions(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "qo"+tag, "Клиент вопросов "+tag)
	author := e.staff(adm, []string{"author"}, nil)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	id := func(r resp, status int) int64 {
		t.Helper()
		expect(t, r, status, "")
		return int64(r.body["id"].(float64))
	}
	topic := id(author.do(http.MethodPost, "/topics", map[string]any{"name": "Вопросы " + tag}), http.StatusCreated)
	other := id(author.do(http.MethodPost, "/topics", map[string]any{"name": "Другая " + tag}), http.StatusCreated)
	clientTopic := id(author.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Клиентская " + tag}), http.StatusCreated)
	sw := id(author.do(http.MethodPost, "/software", map[string]any{"name": "ПО вопросов " + tag, "short_name": "ПВ" + tag}), http.StatusCreated)
	version := func(minor int) int64 {
		return id(author.do(http.MethodPost, "/software/"+itoa(sw)+"/versions", map[string]any{"major": 3, "minor": minor}), http.StatusCreated)
	}
	v31, v32 := version(1), version(2)

	body := func(change map[string]any) map[string]any {
		b := map[string]any{
			"topic_id": topic, "type": "single", "text": " Каким документом оформляется отпуск? ",
			"options": []map[string]any{{"text": "Отпуск", "is_correct": true}, {"text": "Приказ", "is_correct": false}},
		}
		maps.Copy(b, change)
		return b
	}

	// Создание: значения по умолчанию, обрезка пробелов, диапазон версий.
	r := author.do(http.MethodPost, "/questions", body(map[string]any{"software_id": sw, "version_from_id": v31}))
	qid := id(r, http.StatusCreated)
	if r.body["text"] != "Каким документом оформляется отпуск?" || r.body["weight"] != float64(1) || r.body["is_active"] != true ||
		r.body["version_from"] != "3.1" || r.body["version_to"] != nil || r.body["owner_client_id"] != nil || r.body["options_count"] != float64(2) {
		t.Fatalf("вопрос: %v", r.body)
	}
	path := "/questions/" + itoa(qid)

	// Проверки вариантов и версий (FR-Q-4, FR-Q-11).
	for _, bad := range []map[string]any{
		{"options": []map[string]any{{"text": "А", "is_correct": false}, {"text": "Б", "is_correct": false}}},
		{"options": []map[string]any{{"text": "А", "is_correct": true}, {"text": "Б", "is_correct": true}}},
		{"software_id": sw},
		{"software_id": sw, "version_from_id": v32, "version_to_id": v31},
		{"version_from_id": v31},
		{"topic_id": 999999999},
	} {
		expect(t, author.do(http.MethodPost, "/questions", body(bad)), http.StatusUnprocessableEntity, "validation_failed")
	}

	// Права: менеджер не видит вопросы с правильными ответами.
	expect(t, mgr.do(http.MethodGet, "/questions", nil), http.StatusForbidden, "forbidden")
	expect(t, mgr.do(http.MethodGet, path, nil), http.StatusForbidden, "forbidden")
	expect(t, mgr.do(http.MethodPost, "/questions", body(nil)), http.StatusForbidden, "forbidden")

	// Правка неиспользованного вопроса: варианты заменяются, порядок сохраняется.
	r = author.do(http.MethodPut, path, body(map[string]any{
		"type": "multi", "weight": 2.5, "difficulty": 2, "explanation": "Документ «Отпуск»", "is_active": true,
		"options": []map[string]any{{"text": "В", "is_correct": true}, {"text": "Б", "is_correct": true}, {"text": "А", "is_correct": false}},
	}))
	expect(t, r, http.StatusOK, "")
	opts := r.body["options"].([]any)
	if len(opts) != 3 || opts[0].(map[string]any)["text"] != "В" || r.body["weight"] != 2.5 || r.body["software_id"] != nil {
		t.Fatalf("после правки: %v", r.body)
	}

	// Материал клиента: владелец — от темы, в библиотеку не переносится (FR-OWN-1, FR-OWN-3).
	r = author.do(http.MethodPost, "/questions", body(map[string]any{"topic_id": clientTopic}))
	cq := id(r, http.StatusCreated)
	if r.body["owner_client_id"] != float64(own) {
		t.Fatalf("владелец: %v", r.body)
	}
	expect(t, author.do(http.MethodPut, "/questions/"+itoa(cq), body(map[string]any{"topic_id": topic, "is_active": true})),
		http.StatusUnprocessableEntity, "validation_failed")

	// Использованный вопрос: только тема, «версия по» и активность (FR-Q-7).
	used := body(map[string]any{"software_id": sw, "version_from_id": v31, "is_active": true})
	r = author.do(http.MethodPost, "/questions", used)
	uq := id(r, http.StatusCreated)
	upath := "/questions/" + itoa(uq)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE questions SET first_used_at = now() WHERE id = $1`, uq); err != nil {
		t.Fatal(err)
	}
	changed := maps.Clone(used)
	changed["text"] = "Другой текст"
	expect(t, author.do(http.MethodPut, upath, changed), http.StatusConflict, "question_used")
	allowed := maps.Clone(used)
	allowed["version_to_id"], allowed["topic_id"], allowed["is_active"] = v32, other, false
	r = author.do(http.MethodPut, upath, allowed)
	expect(t, r, http.StatusOK, "")
	if r.body["version_to"] != "3.2" || r.body["topic_id"] != float64(other) || r.body["is_active"] != false || r.body["first_used_at"] == nil {
		t.Fatalf("использованный: %v", r.body)
	}
	expect(t, author.do(http.MethodDelete, upath, nil), http.StatusConflict, "question_used")

	// Копия: активна даже при отключённом исходном, не использована, с теми же вариантами;
	// исходный не меняется.
	r = author.do(http.MethodPost, upath+"/clone", nil)
	copyID := id(r, http.StatusCreated)
	if copyID == uq || r.body["is_active"] != true || r.body["first_used_at"] != nil || len(r.body["options"].([]any)) != 2 ||
		r.body["topic_id"] != float64(other) || r.body["version_to"] != "3.2" || r.body["source_question_id"] != float64(uq) {
		t.Fatalf("копия: %v", r.body)
	}

	if got := author.do(http.MethodGet, upath, nil); got.body["is_active"] != false {
		t.Fatalf("исходный после копии: %v", got.body)
	}

	// Список по теме и количество вопросов в темах.
	r = author.do(http.MethodGet, "/questions?topic_id="+itoa(other), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["total"] != float64(2) {
		t.Fatalf("список: %v", r.body)
	}
	if got := author.do(http.MethodGet, "/questions?topic_id="+itoa(other)+"&is_active=true", nil); got.body["total"] != float64(1) {
		t.Fatalf("активные: %v", got.body)
	}

	// Удаление: неиспользованный вопрос удаляется вместе с отключениями для клиентов, а копия,
	// сделанная из него, остаётся и теряет ссылку (решение 74).
	r = author.do(http.MethodPost, "/questions/"+itoa(copyID)+"/clone", nil)
	second := id(r, http.StatusCreated)
	if r.body["source_question_id"] != float64(copyID) {
		t.Fatalf("копия копии: %v", r.body)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO client_question_exclusions (client_id, question_id, excluded_by)
		SELECT $1, $2, id FROM users LIMIT 1`, own, copyID); err != nil {
		t.Fatal(err)
	}
	expect(t, author.do(http.MethodDelete, "/questions/"+itoa(copyID), nil), http.StatusNoContent, "")
	expect(t, author.do(http.MethodGet, "/questions/"+itoa(copyID), nil), http.StatusNotFound, "not_found")
	r = author.do(http.MethodGet, "/questions/"+itoa(second), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["source_question_id"] != nil {
		t.Fatalf("ссылка на удалённый: %v", r.body)
	}

	// Архив: версия, тема и клиент (FR-ARC-2).
	expect(t, author.do(http.MethodPut, "/software-versions/"+itoa(v31), map[string]any{"is_active": false}), http.StatusOK, "")
	expect(t, author.do(http.MethodPost, "/questions", body(map[string]any{"software_id": sw, "version_from_id": v31})),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, author.do(http.MethodPut, upath, allowed), http.StatusOK, "") // уже выбранная версия остаётся

	expect(t, author.do(http.MethodPut, "/topics/"+itoa(topic), map[string]any{"parent_id": nil, "name": "Вопросы " + tag, "is_active": false}),
		http.StatusOK, "")
	expect(t, author.do(http.MethodPost, "/questions", body(nil)), http.StatusConflict, "topic_archived")
	expect(t, author.do(http.MethodPost, path+"/clone", nil), http.StatusConflict, "topic_archived")

	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(own), map[string]any{"code": "qo" + tag, "name": "Клиент", "is_active": false}),
		http.StatusOK, "")
	expect(t, author.do(http.MethodPost, "/questions", body(map[string]any{"topic_id": clientTopic})),
		http.StatusConflict, "client_archived")
	expect(t, author.do(http.MethodPut, "/questions/"+itoa(cq), body(map[string]any{"topic_id": clientTopic, "is_active": true})),
		http.StatusConflict, "client_archived")
}
