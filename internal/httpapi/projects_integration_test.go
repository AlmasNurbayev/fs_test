//go:build integration

// Интеграционные тесты проектов (FR-PT-1, FR-ROLE-2) и справочника ПО (FR-PT-7, решение 71).
package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestProjects(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "po"+tag, "Свой "+tag)
	foreign := newClient(t, adm, "pf"+tag, "Чужой "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	// Создание: код уникален в пределах клиента без учёта регистра.
	r := mgr.do(http.MethodPost, "/projects", map[string]any{
		"client_id": own, "code": "ZUP" + tag, "name": " Миграция ЗУП ", "description": "",
	})
	expect(t, r, http.StatusCreated, "")
	id := int64(r.body["id"].(float64))
	if r.body["name"] != "Миграция ЗУП" || r.body["description"] != nil || r.body["client_name"] != "Свой "+tag {
		t.Fatalf("проект: %v", r.body)
	}
	expect(t, mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "code": "zup" + tag, "name": "Дубль"}),
		http.StatusConflict, "already_exists")
	expect(t, adm.do(http.MethodPost, "/projects", map[string]any{"client_id": foreign, "code": "ZUP" + tag, "name": "У другого клиента"}),
		http.StatusCreated, "")
	expect(t, mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "code": " ", "name": "Х"}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Область видимости: проекты чужого клиента не видны и не меняются.
	list := mgr.do(http.MethodGet, "/projects?q="+tag, nil)
	expect(t, list, http.StatusOK, "")
	if list.body["total"] != float64(1) {
		t.Fatalf("менеджер видит: %v", list.body)
	}
	if all := adm.do(http.MethodGet, "/projects?q="+tag+"&sort=-client", nil); all.body["total"] != float64(2) {
		t.Fatalf("администратор видит: %v", all.body)
	}
	expect(t, mgr.do(http.MethodGet, "/projects?client_id="+itoa(foreign), nil), http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": foreign, "code": "x" + tag, "name": "Взлом"}),
		http.StatusNotFound, "not_found")
	foreignProject := adm.do(http.MethodGet, "/projects?client_id="+itoa(foreign), nil).body["items"].([]any)[0].(map[string]any)
	fid := itoa(int64(foreignProject["id"].(float64)))
	expect(t, mgr.do(http.MethodGet, "/projects/"+fid, nil), http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodPut, "/projects/"+fid, map[string]any{"code": "x", "name": "Взлом", "is_active": true}),
		http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodDelete, "/projects/"+fid, nil), http.StatusNotFound, "not_found")

	// Методист читает все проекты, но не меняет их (решение 26).
	author := e.staff(adm, []string{"author"}, nil)
	expect(t, author.do(http.MethodGet, "/projects/"+fid, nil), http.StatusOK, "")
	expect(t, author.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "code": "a" + tag, "name": "А"}),
		http.StatusForbidden, "forbidden")

	// Правка и архивация.
	r = mgr.do(http.MethodPut, "/projects/"+itoa(id), map[string]any{
		"code": "ZUP" + tag, "name": "Миграция ЗУП 2 → 3", "description": "Группа 1", "is_active": false,
	})
	expect(t, r, http.StatusOK, "")
	if r.body["is_active"] != false || r.body["description"] != "Группа 1" {
		t.Fatalf("после правки: %v", r.body)
	}

	// Клиент в архиве: проект не заводится и из архива не возвращается (FR-PT-1).
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(own), map[string]any{"code": "po" + tag, "name": "Свой " + tag, "is_active": false}),
		http.StatusOK, "")
	expect(t, mgr.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "code": "new" + tag, "name": "Новый"}),
		http.StatusConflict, "client_archived")
	expect(t, mgr.do(http.MethodPut, "/projects/"+itoa(id), map[string]any{"code": "ZUP" + tag, "name": "Миграция", "is_active": true}),
		http.StatusConflict, "client_archived")
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(own), map[string]any{"code": "po" + tag, "name": "Свой " + tag, "is_active": true}),
		http.StatusOK, "")
	expect(t, mgr.do(http.MethodPut, "/projects/"+itoa(id), map[string]any{"code": "ZUP" + tag, "name": "Миграция", "is_active": true}),
		http.StatusOK, "")

	// Удаление: проект без тестов удаляется; клиент с проектом — нет.
	expect(t, adm.do(http.MethodDelete, "/clients/"+itoa(foreign), nil), http.StatusConflict, "client_in_use")
	expect(t, mgr.do(http.MethodDelete, "/projects/"+itoa(id), nil), http.StatusNoContent, "")
	expect(t, mgr.do(http.MethodGet, "/projects/"+itoa(id), nil), http.StatusNotFound, "not_found")
}

func TestSoftware(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	author := e.staff(adm, []string{"author"}, nil)
	mgr := e.staff(adm, []string{"manager"}, nil)

	r := author.do(http.MethodPost, "/software", map[string]any{"name": "1С:ЗУП " + tag, "short_name": "ЗУП" + tag})
	expect(t, r, http.StatusCreated, "")
	sid := itoa(int64(r.body["id"].(float64)))
	expect(t, author.do(http.MethodPost, "/software", map[string]any{"name": "1с:зуп " + tag, "short_name": "Другое" + tag}),
		http.StatusConflict, "already_exists")
	// Менеджер читает справочник и ведёт его (решение 85).
	expect(t, mgr.do(http.MethodPost, "/software", map[string]any{"name": "Менеджера " + unique(), "short_name": "М" + unique()}),
		http.StatusCreated, "")
	expect(t, mgr.do(http.MethodGet, "/software?q="+tag, nil), http.StatusOK, "")

	// Версии: три числа, релиз по умолчанию 0; порядок — числовой (решение 71).
	for _, v := range []map[string]any{
		{"major": 3, "minor": 1, "release": 25}, {"major": 3, "minor": 10}, {"major": 3, "minor": 1}, {"major": 3, "minor": 1, "release": 9},
	} {
		expect(t, author.do(http.MethodPost, "/software/"+sid+"/versions", v), http.StatusCreated, "")
	}
	expect(t, author.do(http.MethodPost, "/software/"+sid+"/versions", map[string]any{"major": 3, "minor": 1, "release": 0}),
		http.StatusConflict, "already_exists")
	card := mgr.do(http.MethodGet, "/software/"+sid, nil)
	expect(t, card, http.StatusOK, "")
	var labels []string
	for _, v := range card.body["versions"].([]any) {
		labels = append(labels, v.(map[string]any)["label"].(string))
	}
	if strings.Join(labels, " ") != "3.1 3.1.9 3.1.25 3.10" {
		t.Fatalf("версии: %v", labels)
	}
	if card.body["software"].(map[string]any)["versions_count"] != float64(4) {
		t.Fatalf("число версий: %v", card.body["software"])
	}

	// Архивация версии; удаление: используемая версия и ПО с версиями не удаляются.
	v0 := card.body["versions"].([]any)[0].(map[string]any)
	vid := itoa(int64(v0["id"].(float64)))
	r = author.do(http.MethodPut, "/software-versions/"+vid, map[string]any{"is_active": false})
	expect(t, r, http.StatusOK, "")
	if r.body["is_active"] != false {
		t.Fatalf("версия: %v", r.body)
	}
	expect(t, author.do(http.MethodDelete, "/software/"+sid, nil), http.StatusConflict, "software_in_use")
	// Версию теста удалить нельзя — внешний ключ tests.software_version_id.
	ctx := context.Background()
	cl := newClient(t, adm, "sw"+tag, "Клиент ПО "+tag)
	var projectID int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO projects (client_id, code, name) VALUES ($1, 'p', 'П') RETURNING id`, cl).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO tests (project_id, client_id, name, pass_score, software_version_id)
		VALUES ($1, $2, 'Тест', 70, $3)`, projectID, cl, v0["id"]); err != nil {
		t.Fatal(err)
	}
	expect(t, author.do(http.MethodDelete, "/software-versions/"+vid, nil), http.StatusConflict, "software_in_use")
	v1 := itoa(int64(card.body["versions"].([]any)[1].(map[string]any)["id"].(float64)))
	expect(t, author.do(http.MethodDelete, "/software-versions/"+v1, nil), http.StatusNoContent, "")

	// Архивация ПО.
	r = author.do(http.MethodPut, "/software/"+sid, map[string]any{"name": "1С:ЗУП " + tag, "short_name": "ЗУП" + tag, "is_active": false})
	expect(t, r, http.StatusOK, "")
	if list := author.do(http.MethodGet, "/software?q="+tag+"&is_active=false", nil); list.body["total"] != float64(1) {
		t.Fatalf("архив ПО: %v", list.body)
	}
	empty := author.do(http.MethodPost, "/software", map[string]any{"name": "Пустое " + tag, "short_name": "П" + tag})
	expect(t, author.do(http.MethodDelete, "/software/"+itoa(int64(empty.body["id"].(float64))), nil), http.StatusNoContent, "")
}
