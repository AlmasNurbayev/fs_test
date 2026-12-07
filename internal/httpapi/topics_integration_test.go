//go:build integration

// Интеграционные тесты тем банка (FR-PT-1a…4, FR-ARC-2, решение 72).
package httpapi

import (
	"context"
	"net/http"
	"testing"
)

func TestTopics(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "to"+tag, "Свой "+tag)
	foreign := newClient(t, adm, "tf"+tag, "Чужой "+tag)
	author := e.staff(adm, []string{"author"}, nil)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	create := func(body map[string]any) int64 {
		t.Helper()
		r := author.do(http.MethodPost, "/topics", body)
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	put := func(id int64, body map[string]any) resp {
		return author.do(http.MethodPut, "/topics/"+itoa(id), body)
	}
	card := func(id int64) map[string]any {
		t.Helper()
		r := author.do(http.MethodGet, "/topics/"+itoa(id), nil)
		expect(t, r, http.StatusOK, "")
		return r.body
	}

	// Дерево библиотеки: подтема получает владельца родителя.
	a := create(map[string]any{"name": "Расчёт " + tag})
	a1 := create(map[string]any{"parent_id": a, "name": "Отпускные"})
	// Казахское название необязательно, пустое — null (решение 80).
	kk := create(map[string]any{"parent_id": a, "name": "Двуязычная", "name_kk": " Демалыс есебі "})
	if got := card(kk)["topic"].(map[string]any); got["name_kk"] != "Демалыс есебі" {
		t.Fatalf("название на казахском: %v", got)
	}
	r0 := author.do(http.MethodPut, "/topics/"+itoa(kk), map[string]any{"parent_id": a, "name": "Двуязычная", "name_kk": " ", "is_active": true})
	if expect(t, r0, http.StatusOK, ""); r0.body["name_kk"] != nil {
		t.Fatalf("название на казахском не очистилось: %v", r0.body)
	}
	expect(t, author.do(http.MethodDelete, "/topics/"+itoa(kk), nil), http.StatusNoContent, "")
	a1a := create(map[string]any{"parent_id": a1, "name": "Средний заработок"})
	a2 := create(map[string]any{"parent_id": a, "name": "Больничные"})
	c := create(map[string]any{"owner_client_id": own, "name": "Тема клиента " + tag})
	if got := card(c)["topic"].(map[string]any); got["owner_client_id"] != float64(own) || got["owner_name"] != "Свой "+tag {
		t.Fatalf("тема клиента: %v", got)
	}
	expect(t, author.do(http.MethodPost, "/topics", map[string]any{"parent_id": a, "name": "отпускные"}),
		http.StatusConflict, "already_exists")
	create(map[string]any{"parent_id": a2, "name": "Отпускные"}) // у другого родителя — можно
	r := author.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "parent_id": a, "name": "Х"})
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")

	// Область видимости: менеджер читает библиотеку и своих клиентов (изменения — в TestBankScope).
	expect(t, mgr.do(http.MethodGet, "/topics?owner=org", nil), http.StatusOK, "")
	expect(t, mgr.do(http.MethodGet, "/topics?owner=client:"+itoa(own), nil), http.StatusOK, "")
	expect(t, mgr.do(http.MethodGet, "/topics?owner=client:"+itoa(foreign), nil), http.StatusNotFound, "not_found")
	fc := create(map[string]any{"owner_client_id": foreign, "name": "Чужая " + tag})
	expect(t, mgr.do(http.MethodGet, "/topics/"+itoa(fc), nil), http.StatusNotFound, "not_found")

	// Перенос: без циклов и только внутри владельца.
	expect(t, put(a, map[string]any{"parent_id": a1a, "name": "Расчёт " + tag, "is_active": true}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, put(a, map[string]any{"parent_id": a, "name": "Расчёт " + tag, "is_active": true}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, put(c, map[string]any{"parent_id": a, "name": "Тема клиента " + tag, "is_active": true}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, put(a1a, map[string]any{"parent_id": a2, "name": "Средний заработок", "is_active": true}), http.StatusOK, "")
	if p := card(a1a)["path"].([]any); len(p) != 2 || p[1].(map[string]any)["id"] != float64(a2) {
		t.Fatalf("путь после переноса: %v", p)
	}

	// Архивация обратима (решение 72): подтема, архивированная отдельно, остаётся в архиве.
	expect(t, put(a1, map[string]any{"parent_id": a, "name": "Отпускные", "is_active": false}), http.StatusOK, "")
	expect(t, put(a, map[string]any{"parent_id": nil, "name": "Расчёт " + tag, "is_active": false}), http.StatusOK, "")
	if got := card(a2); got["archived_by_parent"] != true || got["topic"].(map[string]any)["is_active"] != true {
		t.Fatalf("подтема архивной темы: %v", got)
	}
	expect(t, author.do(http.MethodPost, "/topics", map[string]any{"parent_id": a2, "name": "Новая"}),
		http.StatusConflict, "topic_parent_archived")
	expect(t, put(a1, map[string]any{"parent_id": a, "name": "Отпускные", "is_active": true}),
		http.StatusConflict, "topic_parent_archived")
	expect(t, put(c, map[string]any{"parent_id": nil, "name": "Тема клиента " + tag, "is_active": true}), http.StatusOK, "")
	expect(t, put(a, map[string]any{"parent_id": nil, "name": "Расчёт " + tag, "is_active": true}), http.StatusOK, "")
	if got := card(a1)["topic"].(map[string]any); got["is_active"] != false {
		t.Fatalf("отдельно архивированная подтема вернулась: %v", got)
	}
	expect(t, put(a1, map[string]any{"parent_id": a, "name": "Отпускные", "is_active": true}), http.StatusOK, "")

	// Клиент в архиве: его темы не заводят и не возвращают (FR-ARC-1).
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(own), map[string]any{"code": "to" + tag, "name": "Свой " + tag, "is_active": false}),
		http.StatusOK, "")
	expect(t, author.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Ещё"}),
		http.StatusConflict, "client_archived")
	expect(t, put(c, map[string]any{"parent_id": nil, "name": "Тема клиента " + tag, "is_active": true}),
		http.StatusConflict, "client_archived")
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(own), map[string]any{"code": "to" + tag, "name": "Свой " + tag, "is_active": true}),
		http.StatusOK, "")
	expect(t, put(c, map[string]any{"parent_id": nil, "name": "Тема клиента " + tag, "is_active": true}), http.StatusOK, "")

	// Количество вопросов по версиям ПО (FR-PT-3): границы диапазона включительные.
	ctx := context.Background()
	var sw, v31, v3125, v32 int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO software (name, short_name) VALUES ($1, $2) RETURNING id`,
		"ЗУП "+tag, "З"+tag).Scan(&sw); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		dst                   *int64
		major, minor, release int
	}{{&v31, 3, 1, 0}, {&v3125, 3, 1, 25}, {&v32, 3, 2, 0}} {
		if err := e.pool.QueryRow(ctx, `INSERT INTO software_versions (software_id, major, minor, release)
			VALUES ($1, $2, $3, $4) RETURNING id`, sw, v.major, v.minor, v.release).Scan(v.dst); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []struct {
		software, from, to any
		active             bool
	}{
		{sw, v31, v31, true},   // только 3.1
		{sw, v3125, nil, true}, // с 3.1.25
		{nil, nil, nil, true},  // без ПО
		{sw, v31, nil, false},  // отключён
	} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO questions (topic_id, software_id, version_from_id, version_to_id, type, text, is_active)
			VALUES ($1, $2, $3, $4, 'single', 'Вопрос', $5)`, a1, q.software, q.from, q.to, q.active); err != nil {
			t.Fatal(err)
		}
	}
	got := card(a1)
	want := map[string][2]float64{"3.1": {2, 1}, "3.1.25": {2, 1}, "3.2": {2, 1}}
	versions := got["versions"].([]any)
	if len(versions) != len(want) {
		t.Fatalf("версии: %v", versions)
	}
	for _, v := range versions {
		v := v.(map[string]any)
		w := want[v["label"].(string)]
		if v["questions_total"] != w[0] || v["questions_active"] != w[1] {
			t.Fatalf("версия %v: %v, ждали %v", v["label"], v, w)
		}
	}
	if ns := got["no_software"].(map[string]any); ns["questions_total"] != float64(1) {
		t.Fatalf("без ПО: %v", ns)
	}
	counts := func(query string) map[string]any {
		t.Helper()
		r := author.do(http.MethodGet, "/topics?owner=org"+query, nil)
		expect(t, r, http.StatusOK, "")
		for _, it := range r.body["items"].([]any) {
			if it := it.(map[string]any); it["id"] == float64(a1) {
				return it
			}
		}
		t.Fatalf("тема %d не найдена в дереве", a1)
		return nil
	}
	if it := counts(""); it["questions_total"] != float64(4) || it["questions_active"] != float64(3) {
		t.Fatalf("всего вопросов: %v", it)
	}
	if it := counts("&software_id=" + itoa(sw)); it["questions_total"] != float64(3) || it["questions_active"] != float64(2) {
		t.Fatalf("вопросов ПО: %v", it)
	}

	// Удаление: тема с вопросами или подтемами — только архив (FR-PT-4).
	expect(t, author.do(http.MethodDelete, "/topics/"+itoa(a1), nil), http.StatusConflict, "topic_in_use")
	expect(t, author.do(http.MethodDelete, "/topics/"+itoa(a2), nil), http.StatusConflict, "topic_in_use")
	expect(t, author.do(http.MethodDelete, "/topics/"+itoa(a1a), nil), http.StatusNoContent, "")
	expect(t, author.do(http.MethodGet, "/topics/"+itoa(a1a), nil), http.StatusNotFound, "not_found")
}
