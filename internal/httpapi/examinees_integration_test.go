//go:build integration

// Интеграционные тесты сотрудников клиентов (FR-CL-4, FR-CL-7, FR-CL-8, FR-ROLE-2).
package httpapi

import (
	"net/http"
	"testing"
)

func TestExaminees(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "eo"+tag, "Свой "+tag)
	foreign := newClient(t, adm, "ef"+tag, "Чужой "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	// Автогенерация: одинаковые ФИО получают разные логины, пароли — один раз (FR-CL-7).
	surname := "Тестов" + tag
	r := mgr.do(http.MethodPost, "/clients/"+itoa(own)+"/examinees/generate", map[string]any{
		"full_names": []string{" " + surname + "  Иван Иванович ", "", surname + " Иван Ильич"},
		"position":   "Бухгалтер", "department": "Расчётный отдел",
	})
	expect(t, r, http.StatusCreated, "")
	items := r.body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("создано %d, ожидалось 2 (пустая строка пропускается)", len(items))
	}
	first := items[0].(map[string]any)
	x1 := first["examinee"].(map[string]any)
	x2 := items[1].(map[string]any)["examinee"].(map[string]any)
	base := "testov" + tag + ".ii"
	if x1["login"] != base || x2["login"] != base+"2" {
		t.Fatalf("логины: %v, %v", x1["login"], x2["login"])
	}
	if x1["full_name"] != surname+" Иван Иванович" || x1["position"] != "Бухгалтер" || x1["department"] != "Расчётный отдел" {
		t.Fatalf("сотрудник: %v", x1)
	}
	pw := first["password"].(string)
	id := int64(x1["id"].(float64))

	// Сотрудник входит выданным паролем, менять его не обязан (решение 66).
	ex := e.client()
	r = ex.login(base, pw)
	expect(t, r, http.StatusOK, "")
	if r.body["must_change_password"] != false {
		t.Fatalf("тестируемому не нужна смена пароля: %v", r.body)
	}

	// Список, поиск, чужой клиент.
	list := mgr.do(http.MethodGet, "/clients/"+itoa(own)+"/examinees?q="+surname+"&sort=-login", nil)
	expect(t, list, http.StatusOK, "")
	if list.body["total"] != float64(2) || list.body["items"].([]any)[0].(map[string]any)["login"] != base+"2" {
		t.Fatalf("список: %v", list.body)
	}
	expect(t, mgr.do(http.MethodGet, "/clients/"+itoa(foreign)+"/examinees", nil), http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodPost, "/clients/"+itoa(foreign)+"/examinees/generate", map[string]any{"full_names": []string{"Х Х"}}),
		http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodPost, "/clients/"+itoa(own)+"/examinees/generate", map[string]any{"full_names": []string{"  "}}),
		http.StatusUnprocessableEntity, "validation_failed")

	// История должностей: запись задним числом не меняет текущие значения (FR-CL-8).
	r = mgr.do(http.MethodPost, "/examinees/"+itoa(id)+"/job-history", map[string]any{
		"position": "Старший бухгалтер", "department": "Расчётный отдел",
	})
	expect(t, r, http.StatusCreated, "")
	r = mgr.do(http.MethodPost, "/examinees/"+itoa(id)+"/job-history", map[string]any{
		"position": "Стажёр", "valid_from": "2020-01-01",
	})
	expect(t, r, http.StatusCreated, "")
	card := mgr.do(http.MethodGet, "/examinees/"+itoa(id), nil)
	expect(t, card, http.StatusOK, "")
	if pos := card.body["examinee"].(map[string]any)["position"]; pos != "Старший бухгалтер" {
		t.Fatalf("текущая должность: %v", pos)
	}
	if h := card.body["history"].([]any); len(h) != 3 || h[2].(map[string]any)["valid_from"] != "2020-01-01" {
		t.Fatalf("история: %v", h)
	}
	expect(t, mgr.do(http.MethodPost, "/examinees/"+itoa(id)+"/job-history", map[string]any{}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Блокировка завершает сессии; сброс пароля выдаёт новый.
	expect(t, mgr.do(http.MethodPut, "/examinees/"+itoa(id), map[string]any{
		"full_name": surname + " Иван", "personnel_no": "007", "is_active": false,
	}), http.StatusOK, "")
	expect(t, ex.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "")
	expect(t, e.client().login(base, pw), http.StatusUnauthorized, "invalid_credentials")
	expect(t, mgr.do(http.MethodPut, "/examinees/"+itoa(id), map[string]any{
		"full_name": surname + " Иван", "is_active": true,
	}), http.StatusOK, "")
	r = mgr.do(http.MethodPut, "/examinees/"+itoa(id)+"/password", nil)
	expect(t, r, http.StatusOK, "")
	expect(t, e.client().login(base, r.body["generated_password"].(string)), http.StatusOK, "")

	// Чужой менеджер и методист сотрудника не видят.
	other := e.staff(adm, []string{"manager"}, []int64{foreign})
	expect(t, other.do(http.MethodGet, "/examinees/"+itoa(id), nil), http.StatusNotFound, "not_found")
	author := e.staff(adm, []string{"author"}, nil)
	expect(t, author.do(http.MethodGet, "/examinees/"+itoa(id), nil), http.StatusForbidden, "forbidden")

	// Все клиенты: менеджер видит только сотрудников своих клиентов, с названием клиента.
	expect(t, adm.do(http.MethodPost, "/clients/"+itoa(foreign)+"/examinees/generate", map[string]any{
		"full_names": []string{surname + " Чужой"},
	}), http.StatusCreated, "")
	all := mgr.do(http.MethodGet, "/examinees?q="+surname+"&sort=client", nil)
	expect(t, all, http.StatusOK, "")
	if all.body["total"] != float64(2) || all.body["items"].([]any)[0].(map[string]any)["client_name"] != "Свой "+tag {
		t.Fatalf("все клиенты у менеджера: %v", all.body)
	}
	if all = adm.do(http.MethodGet, "/examinees?q="+surname, nil); all.body["total"] != float64(3) {
		t.Fatalf("все клиенты у администратора: %v", all.body)
	}
	// Тестируемых нет в разделе пользователей.
	if users := adm.do(http.MethodGet, "/users?q="+surname, nil); users.body["total"] != float64(0) {
		t.Fatalf("тестируемые в /users: %v", users.body)
	}

	// Клиента с сотрудниками удалить нельзя (FR-CL-3).
	expect(t, adm.do(http.MethodDelete, "/clients/"+itoa(own), nil), http.StatusConflict, "client_in_use")
}
