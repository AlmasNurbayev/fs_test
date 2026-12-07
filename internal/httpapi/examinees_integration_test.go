//go:build integration

// Интеграционные тесты сотрудников клиентов (FR-CL-4, FR-CL-7, FR-CL-8, FR-ROLE-2).
package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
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
		"people": []map[string]any{
			{"full_name": " " + surname + "  Иван Иванович "}, {"full_name": surname + " Иван Ильич"},
		},
		"position": "Бухгалтер", "department": "Расчётный отдел",
	})
	expect(t, r, http.StatusCreated, "")
	items := r.body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("создано %d, ожидалось 2", len(items))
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
	expect(t, mgr.do(http.MethodPost, "/clients/"+itoa(foreign)+"/examinees/generate", map[string]any{"people": []map[string]any{{"full_name": "Х Х"}}}),
		http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodPost, "/clients/"+itoa(own)+"/examinees/generate", map[string]any{"people": []map[string]any{{"full_name": "  "}}}),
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
		"people": []map[string]any{{"full_name": surname + " Чужой"}},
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

// Решение 70: повторная загрузка списка. Табельный номер — жёсткий запрет (в том числе
// индексом БД), совпадение ФИО — только с подтверждением allow_name_match.
func TestExamineeDuplicates(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	cl := newClient(t, adm, "dup"+tag, "Дубли "+tag)
	other := newClient(t, adm, "dupo"+tag, "Другой "+tag)
	path := "/clients/" + itoa(cl) + "/examinees/generate"
	name := "Дублев" + tag + " Иван"

	expect(t, adm.do(http.MethodPost, path, map[string]any{
		"people": []map[string]any{{"full_name": name, "personnel_no": "007"}},
	}), http.StatusCreated, "")

	// Повтор того же списка с новой строкой: не создаётся никто, ответ перечисляет совпадения.
	r := adm.do(http.MethodPost, path, map[string]any{"people": []map[string]any{
		{"full_name": "Другой" + tag + " Пётр", "personnel_no": "007"}, // номер занят
		{"full_name": strings.ToUpper(name)},                           // ФИО есть у клиента
		{"full_name": "Новый" + tag + " Олег", "personnel_no": "100"},
		{"full_name": "Новый" + tag + "  олег", "personnel_no": "100"}, // повтор строки 2
	}})
	expect(t, r, http.StatusConflict, "examinee_duplicates")
	rows := r.body["details"].(map[string]any)["rows"].([]any)
	got := map[string]bool{}
	for _, x := range rows {
		m := x.(map[string]any)
		got[fmt.Sprintf("%v:%v:%v", m["row"], m["reason"], m["hard"])] = true
	}
	for _, want := range []string{"0:personnel_no_taken:true", "1:name_exists:false", "3:personnel_no_repeated:true", "3:name_repeated:false"} {
		if !got[want] {
			t.Errorf("нет совпадения %s в %v", want, rows)
		}
	}
	if len(rows) != 4 {
		t.Errorf("совпадений %d, ожидалось 4: %v", len(rows), rows)
	}
	if list := adm.do(http.MethodGet, "/clients/"+itoa(cl)+"/examinees", nil); list.body["total"] != float64(1) {
		t.Fatalf("при совпадениях никто не создаётся: %v", list.body)
	}

	// Тёзка с подтверждением создаётся; номер 007 у другого клиента разрешён.
	expect(t, adm.do(http.MethodPost, path, map[string]any{"people": []map[string]any{
		{"full_name": name, "allow_name_match": true},
		{"full_name": "Новый" + tag + " Олег", "personnel_no": "100"},
	}}), http.StatusCreated, "")
	expect(t, adm.do(http.MethodPost, "/clients/"+itoa(other)+"/examinees/generate", map[string]any{
		"people": []map[string]any{{"full_name": name, "personnel_no": "007"}},
	}), http.StatusCreated, "")
	// allow_name_match не обходит запрет по номеру.
	expect(t, adm.do(http.MethodPost, path, map[string]any{"people": []map[string]any{
		{"full_name": "Третий" + tag + " Ян", "personnel_no": "100", "allow_name_match": true},
	}}), http.StatusConflict, "examinee_duplicates")

	// Правка карточки: занятый номер — ошибка поля.
	list := adm.do(http.MethodGet, "/clients/"+itoa(cl)+"/examinees?q=Новый"+tag, nil)
	xID := int64(list.body["items"].([]any)[0].(map[string]any)["id"].(float64))
	r = adm.do(http.MethodPut, "/examinees/"+itoa(xID), map[string]any{
		"full_name": "Новый" + tag + " Олег", "personnel_no": "007", "is_active": true,
	})
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	if f := r.body["details"].(map[string]any)["fields"].(map[string]any); f["personnel_no"] != "taken" {
		t.Fatalf("ошибка поля: %v", f)
	}

	// Индекс БД — последний рубеж, если проверку сервиса обошли (решение 70).
	_, err := e.pool.Exec(context.Background(),
		`UPDATE examinees SET personnel_no = '007' WHERE id = $1`, xID)
	if apiErr := apierr.FromDB(err); apiErr == nil || apiErr.Code != "personnel_no_taken" {
		t.Fatalf("индекс examinees_client_personnel_no_uq: %v", err)
	}
}
