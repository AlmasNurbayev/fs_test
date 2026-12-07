//go:build integration

// Интеграционные тесты вопросов банка (FR-Q-1…4, FR-Q-7, FR-Q-11, FR-OWN-1, FR-OWN-3, FR-ARC-2).
package httpapi

import (
	"context"
	"maps"
	"net/http"
	"slices"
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
			"options":   []map[string]any{{"text": "Отпуск", "is_correct": true}, {"text": "Приказ", "is_correct": false}},
			"image_ids": []int64{},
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

func TestQuestionsListAndBulk(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "qb"+tag, "Клиент списка "+tag)
	author := e.staff(adm, []string{"author"}, nil)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	topic := id(author.do(http.MethodPost, "/topics", map[string]any{"name": "Список " + tag}))
	child := id(author.do(http.MethodPost, "/topics", map[string]any{"name": "Подтема " + tag, "parent_id": topic}))
	clientTopic := id(author.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Клиентская " + tag}))
	question := func(topicID int64, text string, change map[string]any) int64 {
		b := map[string]any{
			"topic_id": topicID, "type": "single", "text": text,
			"options": []map[string]any{{"text": "Да", "is_correct": true}, {"text": "Нет", "is_correct": false}},
		}
		maps.Copy(b, change)
		return id(author.do(http.MethodPost, "/questions", b))
	}
	vacation := question(topic, "Как оформляется отпуск?", map[string]any{"difficulty": 2})
	pay := question(topic, "Как начисляются отпускные?", map[string]any{"type": "multi"})
	sick := question(child, "Кто оплачивает больничный?", map[string]any{"is_active": false})
	foreign := question(clientTopic, "Отпуск у клиента", nil)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE questions SET first_used_at = now() WHERE id = $1`, pay); err != nil {
		t.Fatal(err)
	}

	// Фильтры, поиск и сортировка (FR-Q-5, NFR-P-5).
	found := func(query string) []int64 {
		t.Helper()
		r := author.do(http.MethodGet, "/questions?"+query, nil)
		expect(t, r, http.StatusOK, "")
		var out []int64
		for _, item := range r.body["items"].([]any) {
			out = append(out, int64(item.(map[string]any)["id"].(float64)))
		}
		return out
	}
	base := "topic_id=" + itoa(topic)
	for query, want := range map[string][]int64{
		base:                                             {vacation, pay},
		base + "&subtopics=true":                         {vacation, pay, sick},
		base + "&subtopics=true&sort=-id":                {sick, pay, vacation},
		base + "&type=multi":                             {pay},
		base + "&difficulty=2":                           {vacation},
		base + "&difficulty=0":                           {pay},
		base + "&used=true":                              {pay},
		base + "&used=false":                             {vacation},
		base + "&subtopics=true&is_active=false":         {sick},
		base + "&q=%D0%BE%D1%82%D0%BF%D1%83%D1%81%D0%BA": {vacation, pay}, // «отпуск» — и «отпускные»
		base + "&q=%D0%BE%D1%82%D0%BF%D1%83%D1%81%D0%BA+%D0%BD%D0%B0%D1%87%D0%B8%D1%81%D0%BB": {pay}, // «отпуск начисл»
		base + "&q=%27+%7C+%21":                  nil, // «' | !» — не оператор и не ошибка
		"owner=client:" + itoa(own):              {foreign},
		"owner=org&" + base:                      {vacation, pay},
		"owner=client:" + itoa(own) + "&" + base: nil,
	} {
		if got := found(query); !slices.Equal(got, want) {
			t.Errorf("%s: %v, ждали %v", query, got, want)
		}
	}

	// Библиотека — без материала клиентов (FR-OWN-4): самый новый из них не попадает в начало списка.
	if got := found("owner=org&sort=-id&limit=200"); slices.Contains(got, foreign) || !slices.Contains(got, vacation) {
		t.Errorf("библиотека: %v", got)
	}

	// Массовые действия: целиком или никак.
	bulk := func(action string, topicID int64, ids ...int64) resp {
		b := map[string]any{"action": action, "ids": ids}
		if topicID != 0 {
			b["topic_id"] = topicID
		}
		return author.do(http.MethodPost, "/questions/bulk", b)
	}
	rejected := func(r resp, want map[int64]string) {
		t.Helper()
		expect(t, r, http.StatusConflict, "bulk_rejected")
		got := map[int64]string{}
		for _, item := range r.body["details"].(map[string]any)["items"].([]any) {
			m := item.(map[string]any)
			got[int64(m["id"].(float64))] = m["code"].(string)
		}
		if !maps.Equal(got, want) {
			t.Fatalf("причины: %v, ждали %v", got, want)
		}
	}
	changed := func(r resp, want int) {
		t.Helper()
		expect(t, r, http.StatusOK, "")
		if r.body["changed"] != float64(want) {
			t.Fatalf("изменено: %v, ждали %d", r.body, want)
		}
	}
	expect(t, mgr.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "delete", "ids": []int64{vacation}}),
		http.StatusForbidden, "forbidden")
	expect(t, bulk("move", 0, vacation), http.StatusUnprocessableEntity, "validation_failed")

	rejected(bulk("delete", 0, vacation, pay, 999999999), map[int64]string{pay: "question_used", 999999999: "not_found"})
	rejected(bulk("move", child, vacation, foreign), map[int64]string{foreign: "foreign_owner"})
	if got := found(base); !slices.Equal(got, []int64{vacation, pay}) {
		t.Fatalf("после отказа ничего не должно меняться: %v", got)
	}

	changed(bulk("move", child, vacation, pay, sick), 2) // использованный переносится, лежащий там не считается
	changed(bulk("deactivate", 0, vacation, pay, sick), 2)
	changed(bulk("delete", 0, vacation, sick), 2)
	if got := found("topic_id=" + itoa(child)); !slices.Equal(got, []int64{pay}) {
		t.Fatalf("после удаления: %v", got)
	}

	expect(t, author.do(http.MethodPut, "/topics/"+itoa(topic), map[string]any{"parent_id": nil, "name": "Список " + tag, "is_active": false}),
		http.StatusOK, "")
	expect(t, bulk("move", child, pay), http.StatusConflict, "topic_archived")
}
