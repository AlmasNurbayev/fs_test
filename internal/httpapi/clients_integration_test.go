//go:build integration

// Интеграционные тесты клиентов (FR-CL-1…3, FR-ROLE-2, NFR-P-5).
package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// newClient создаёт клиента от имени c и возвращает его ID.
func newClient(t *testing.T, c *client, code, name string) int64 {
	t.Helper()
	r := c.do(http.MethodPost, "/clients", map[string]any{"code": code, "name": name})
	expect(t, r, http.StatusCreated, "")
	return int64(r.body["id"].(float64))
}

// staff заводит сотрудника с ролями и клиентами и входит под ним (пароль уже сменён).
func (e *env) staff(adm *client, roles []string, clientIDs []int64) *client {
	e.t.Helper()
	login := "st" + unique()
	if clientIDs == nil {
		clientIDs = []int64{}
	}
	expect(e.t, adm.do(http.MethodPost, "/users", map[string]any{
		"login": login, "full_name": "Сотрудник " + login, "roles": roles,
		"client_ids": clientIDs, "password": "staff-pass-1",
	}), http.StatusCreated, "")
	c := e.client()
	expect(e.t, c.login(login, "staff-pass-1"), http.StatusOK, "")
	c.changePassword("staff-pass-1", "staff-own-pass")
	return c
}

func listCodes(t *testing.T, r resp) []string {
	t.Helper()
	expect(t, r, http.StatusOK, "")
	var codes []string
	for _, it := range r.body["items"].([]any) {
		codes = append(codes, it.(map[string]any)["code"].(string))
	}
	return codes
}

// FR-CL-1, FR-CL-2, NFR-P-5: создание, проверка полей, поиск, фильтр и сортировка.
func TestClientsCRUD(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")

	tag := unique()
	r := adm.do(http.MethodPost, "/clients", map[string]any{
		"code": " a" + tag + " ", "name": "Альфа " + tag, "inn": "", "email": "office@alpha.kz", "phone": "+7 700 000 00 00",
	})
	expect(t, r, http.StatusCreated, "")
	if r.body["code"] != "a"+tag || r.body["inn"] != nil || r.body["is_active"] != true {
		t.Fatalf("поля клиента не приведены: %v", r.body)
	}
	aID := int64(r.body["id"].(float64))
	newClient(t, adm, "b"+tag, "Бета "+tag)

	// Код уникален без учёта регистра.
	expect(t, adm.do(http.MethodPost, "/clients", map[string]any{"code": "A" + tag, "name": "Дубль"}),
		http.StatusConflict, "already_exists")
	// Ошибки полей.
	r = adm.do(http.MethodPost, "/clients", map[string]any{"code": "c" + tag, "name": "   ", "email": "нет почты"})
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	fields := r.body["details"].(map[string]any)["fields"].(map[string]any)
	if fields["name"] != "required" || fields["email"] != "invalid" {
		t.Fatalf("ошибки полей: %v", fields)
	}

	// Поиск по коду и названию, сортировка по убыванию кода.
	if got := listCodes(t, adm.do(http.MethodGet, "/clients?q="+tag+"&sort=-code", nil)); strings.Join(got, ",") != "b"+tag+",a"+tag {
		t.Fatalf("сортировка по убыванию кода: %v", got)
	}
	if got := listCodes(t, adm.do(http.MethodGet, "/clients?q=Альфа "+tag, nil)); len(got) != 1 {
		t.Fatalf("поиск по названию: %v", got)
	}

	// Изменение: PUT заменяет все поля.
	r = adm.do(http.MethodPut, "/clients/"+itoa(aID), map[string]any{
		"code": "a" + tag, "name": "Альфа-Групп " + tag, "note": "договор 1", "is_active": true,
	})
	expect(t, r, http.StatusOK, "")
	if r.body["name"] != "Альфа-Групп "+tag || r.body["email"] != nil {
		t.Fatalf("PUT заменяет все поля: %v", r.body)
	}
	expect(t, adm.do(http.MethodGet, "/clients/"+itoa(aID), nil), http.StatusOK, "")
	expect(t, adm.do(http.MethodGet, "/clients/999999999", nil), http.StatusNotFound, "not_found")
}

// FR-CL-3, FR-OWN-6: архивация клиента архивирует проекты и материалы; клиент со связями
// не удаляется, без связей — удаляется.
func TestClientsArchiveAndDelete(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	id := newClient(t, adm, "arc"+tag, "Архивный "+tag)

	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO projects (client_id, code, name) VALUES ($1, 'p1', 'Проект')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO topics (owner_client_id, name) VALUES ($1, 'Тема клиента')`, id); err != nil {
		t.Fatal(err)
	}

	expect(t, adm.do(http.MethodDelete, "/clients/"+itoa(id), nil), http.StatusConflict, "client_in_use")

	// Сотрудник клиента входит до архивации.
	r := adm.do(http.MethodPost, "/clients/"+itoa(id)+"/examinees/generate", map[string]any{
		"people": []map[string]any{{"full_name": "Архивов" + tag + " Иван"}},
	})
	expect(t, r, http.StatusCreated, "")
	gen := r.body["items"].([]any)[0].(map[string]any)
	xLogin := gen["examinee"].(map[string]any)["login"].(string)
	xID := int64(gen["examinee"].(map[string]any)["id"].(float64))
	xPassword := gen["password"].(string)
	ex := e.client()
	expect(t, ex.login(xLogin, xPassword), http.StatusOK, "")

	r = adm.do(http.MethodPut, "/clients/"+itoa(id), map[string]any{"code": "arc" + tag, "name": "Архивный", "is_active": false})
	expect(t, r, http.StatusOK, "")

	// Решение 67: архивация блокирует вход сотрудников и завершает их сессии.
	expect(t, ex.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "")
	expect(t, e.client().login(xLogin, xPassword), http.StatusUnauthorized, "invalid_credentials")
	if card := adm.do(http.MethodGet, "/examinees/"+itoa(xID), nil); card.body["examinee"].(map[string]any)["is_active"] != false {
		t.Fatalf("сотрудник архивного клиента активен: %v", card.body)
	}
	// FR-ARC-1: у клиента в архиве сотрудников не заводят и не разблокируют.
	expect(t, adm.do(http.MethodPost, "/clients/"+itoa(id)+"/examinees/generate", map[string]any{
		"people": []map[string]any{{"full_name": "Новиков" + tag + " Пётр"}},
	}), http.StatusConflict, "client_archived")
	unblock := map[string]any{"full_name": "Архивов" + tag + " Иван", "is_active": true}
	expect(t, adm.do(http.MethodPut, "/examinees/"+itoa(xID), unblock), http.StatusConflict, "client_archived")
	// Возврат клиента из архива сотрудников не разблокирует.
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(id), map[string]any{"code": "arc" + tag, "name": "Архивный", "is_active": true}),
		http.StatusOK, "")
	expect(t, e.client().login(xLogin, xPassword), http.StatusUnauthorized, "invalid_credentials")
	// …разблокируют по одному, когда клиент активен.
	expect(t, adm.do(http.MethodPut, "/examinees/"+itoa(xID), unblock), http.StatusOK, "")
	expect(t, e.client().login(xLogin, xPassword), http.StatusOK, "")
	expect(t, adm.do(http.MethodPut, "/clients/"+itoa(id), map[string]any{"code": "arc" + tag, "name": "Архивный", "is_active": false}),
		http.StatusOK, "")
	var activeProjects, activeTopics int
	if err := e.pool.QueryRow(ctx, `SELECT
	    (SELECT count(*) FROM projects WHERE client_id = $1 AND is_active),
	    (SELECT count(*) FROM topics WHERE owner_client_id = $1 AND is_active)`, id).Scan(&activeProjects, &activeTopics); err != nil {
		t.Fatal(err)
	}
	if activeProjects != 0 || activeTopics != 0 {
		t.Fatalf("после архивации активны проекты: %d, темы: %d", activeProjects, activeTopics)
	}
	if got := listCodes(t, adm.do(http.MethodGet, "/clients?q="+tag+"&is_active=false", nil)); len(got) != 1 {
		t.Fatalf("архив: %v", got)
	}
	if got := listCodes(t, adm.do(http.MethodGet, "/clients?q="+tag+"&is_active=true", nil)); len(got) != 0 {
		t.Fatalf("активные: %v", got)
	}

	empty := newClient(t, adm, "del"+tag, "Пустой")
	expect(t, adm.do(http.MethodDelete, "/clients/"+itoa(empty), nil), http.StatusNoContent, "")
	expect(t, adm.do(http.MethodGet, "/clients/"+itoa(empty), nil), http.StatusNotFound, "not_found")
}

// FR-ROLE-2: менеджер видит и ведёт только своих клиентов; методист только читает.
func TestClientsScope(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "own"+tag, "Свой "+tag)
	foreign := newClient(t, adm, "for"+tag, "Чужой "+tag)

	mgr := e.staff(adm, []string{"manager"}, []int64{own})
	if got := listCodes(t, mgr.do(http.MethodGet, "/clients?q="+tag, nil)); strings.Join(got, ",") != "own"+tag {
		t.Fatalf("менеджер видит: %v", got)
	}
	expect(t, mgr.do(http.MethodGet, "/clients/"+itoa(foreign), nil), http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodPut, "/clients/"+itoa(foreign), map[string]any{"code": "for" + tag, "name": "Взлом", "is_active": true}),
		http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodDelete, "/clients/"+itoa(foreign), nil), http.StatusNotFound, "not_found")

	// Созданный менеджером клиент попадает в его список.
	created := newClient(t, mgr, "new"+tag, "Новый "+tag)
	expect(t, mgr.do(http.MethodGet, "/clients/"+itoa(created), nil), http.StatusOK, "")
	expect(t, mgr.do(http.MethodDelete, "/clients/"+itoa(created), nil), http.StatusNoContent, "")

	// Единственного клиента менеджера удалить нельзя: менеджер стал бы видеть всех.
	expect(t, adm.do(http.MethodDelete, "/clients/"+itoa(own), nil), http.StatusConflict, "client_in_use")

	author := e.staff(adm, []string{"author"}, nil)
	if got := listCodes(t, author.do(http.MethodGet, "/clients?q="+tag, nil)); len(got) != 2 {
		t.Fatalf("методист видит: %v", got)
	}
	expect(t, author.do(http.MethodPost, "/clients", map[string]any{"code": "x" + tag, "name": "Х"}),
		http.StatusForbidden, "forbidden")
}

// FR-ROLE-2, решение 114: кто из менеджеров видит клиента — привязанные и не ограниченные.
func TestClientManagers(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "cm"+tag, "Свой "+tag)
	other := newClient(t, adm, "co"+tag, "Чужой "+tag)
	meID := func(c *client) float64 { return c.do(http.MethodGet, "/me", nil).body["id"].(float64) }

	bound := e.staff(adm, []string{"manager"}, []int64{own, other})
	foreign := e.staff(adm, []string{"manager"}, []int64{other})
	free := e.staff(adm, []string{"manager"}, nil)
	boundID, foreignID, freeID := meID(bound), meID(foreign), meID(free)

	r := adm.do(http.MethodGet, "/clients/"+itoa(own)+"/managers", nil)
	expect(t, r, http.StatusOK, "")
	found := map[float64]map[string]any{}
	firstFree := -1
	for i, it := range r.body["items"].([]any) {
		m := it.(map[string]any)
		found[m["id"].(float64)] = m
		if m["all_clients"] == true && firstFree < 0 {
			firstFree = i
		} else if m["all_clients"] == false && firstFree >= 0 {
			t.Errorf("привязанные менеджеры должны идти первыми: %v", r.body["items"])
		}
	}
	if m := found[boundID]; m == nil || m["all_clients"] != false {
		t.Errorf("привязанный менеджер: %v", m)
	}
	if m := found[freeID]; m == nil || m["all_clients"] != true {
		t.Errorf("менеджер без привязок: %v", m)
	}
	if found[foreignID] != nil {
		t.Error("менеджер другого клиента не должен быть в списке")
	}

	// Список — только администратору: привязки меняет он.
	expect(t, bound.do(http.MethodGet, "/clients/"+itoa(own)+"/managers", nil), http.StatusForbidden, "forbidden")
	expect(t, adm.do(http.MethodGet, "/clients/999999999/managers", nil), http.StatusNotFound, "not_found")
}
