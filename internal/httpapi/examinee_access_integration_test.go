//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// FR-AS-4, FR-AT-1, FR-AU-2: вход по ссылке, «Мои тестирования» и то, что сессия по ссылке
// не открывает ничего, кроме своего назначения.
func TestExamineeAccess(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "exa"+tag, "Вход тестируемых "+tag)

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	r := adm.do(http.MethodPost, "/clients/"+itoa(own)+"/examinees/generate", map[string]any{
		"people":   []map[string]any{{"full_name": "Абаев " + tag}, {"full_name": "Борисов " + tag}},
		"position": "Бухгалтер",
	})
	expect(t, r, http.StatusCreated, "")
	type person struct {
		id              int64
		login, password string
	}
	var people []person
	for _, x := range r.body["items"].([]any) {
		m := x.(map[string]any)
		ex := m["examinee"].(map[string]any)
		people = append(people, person{int64(ex["id"].(float64)), ex["login"].(string), m["password"].(string)})
	}
	a, b := people[0], people[1]

	project := id(adm.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Проект"}))
	topic := id(adm.do(http.MethodPost, "/topics", map[string]any{"name": "Вход " + tag}))
	id(adm.do(http.MethodPost, "/questions", map[string]any{
		"topic_id": topic, "type": "single", "text": "Секретный вопрос " + tag,
		"options": []map[string]any{{"text": "Да", "is_correct": true}, {"text": "Нет", "is_correct": false}},
	}))
	newTest := func(name string) int64 {
		x := id(adm.do(http.MethodPost, "/tests", map[string]any{
			"project_id": project, "name": name, "name_kk": nil, "lang_ru": true, "lang_kk": false,
			"description": "Инструкция " + name, "software_version_id": nil, "time_limit_sec": 1800,
			"pass_mode": "percent", "pass_score": 70, "max_attempts": 2, "shuffle_questions": true,
			"shuffle_options": true, "result_visibility": "summary", "issue_certificate": false,
			"rules": []any{map[string]any{"topic_id": topic, "include_subtopics": true, "question_count": 1}},
		}))
		expect(t, adm.do(http.MethodPost, "/tests/"+itoa(x)+"/publish", nil), http.StatusOK, "")
		return x
	}
	loc, err := time.LoadLocation("Asia/Almaty")
	if err != nil {
		t.Fatal(err)
	}
	assign := func(testID int64, access string, ids ...int64) []map[string]any {
		t.Helper()
		r := adm.do(http.MethodPost, "/assignments", map[string]any{
			"test_id": testID, "examinee_ids": ids, "time_zone": "Asia/Almaty", "access_method": access,
			"ends_at": time.Now().In(loc).AddDate(0, 0, 2).Format("2006-01-02T15:04"),
		})
		expect(t, r, http.StatusCreated, "")
		var out []map[string]any
		for _, x := range r.body["created"].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	num := func(m map[string]any) int64 { return int64(m["id"].(float64)) }
	tokenOf := func(m map[string]any) string {
		t.Helper()
		u, err := url.Parse(m["link"].(map[string]any)["url"].(string))
		if err != nil || u.Path != "/link" || u.Fragment == "" {
			t.Fatalf("ссылка: %v %v", m["link"], err)
		}
		return u.Fragment
	}
	byLink := newTest("По ссылке")
	byPassword := newTest("По паролю")
	created := assign(byLink, "link", a.id, b.id)
	linkA, linkB := num(created[0]), num(created[1])
	token := tokenOf(created[0])
	passwordA := num(assign(byPassword, "password", a.id)[0])

	enter := func(token string) (*client, resp) {
		c := e.client()
		return c, c.do(http.MethodPost, "/auth/link", map[string]string{"token": token})
	}
	mine := func(c *client) map[int64]map[string]any {
		t.Helper()
		r := c.do(http.MethodGet, "/me/assignments", nil)
		expect(t, r, http.StatusOK, "")
		if strings.Contains(string(r.raw), "Секретный вопрос") {
			t.Fatalf("вопрос виден до старта: %s", r.raw)
		}
		out := map[int64]map[string]any{}
		for _, x := range r.body["items"].([]any) {
			m := x.(map[string]any)
			out[num(m)] = m
		}
		return out
	}

	// Неизвестная и испорченная ссылка.
	_, r = enter("нет")
	expect(t, r, http.StatusNotFound, "link_invalid")
	_, r = enter(strings.Repeat("A", len(token)))
	expect(t, r, http.StatusNotFound, "link_invalid")

	link, r := enter(token)
	expect(t, r, http.StatusOK, "")
	if r.body["via_link"] != true || r.body["login"] != a.login || r.body["must_change_password"] != false {
		t.Fatalf("вход по ссылке: %v", r.body)
	}
	var withinDeadline bool
	if err := e.pool.QueryRow(ctx, `SELECT bool_and(s.expires_at <= x.ends_at) FROM auth_sessions s
		JOIN access_links l ON l.id = s.access_link_id JOIN assignments x ON x.id = l.assignment_id
		WHERE x.id = $1`, linkA).Scan(&withinDeadline); err != nil || !withinDeadline {
		t.Fatalf("сессия живёт дольше срока назначения: %v %v", withinDeadline, err)
	}

	// По ссылке видно только её назначение, по паролю — все свои, чужих — никому.
	got := mine(link)
	if len(got) != 1 || got[linkA]["state"] != "available" || got[linkA]["question_count"] != float64(1) ||
		got[linkA]["attempts_total"] != float64(1) || got[linkA]["description"] != "Инструкция По ссылке" {
		t.Fatalf("по ссылке: %v", got)
	}
	pass := e.client()
	expect(t, pass.login(a.login, a.password), http.StatusOK, "")
	if got = mine(pass); len(got) != 2 || got[linkA] == nil || got[passwordA]["attempts_total"] != float64(2) {
		t.Fatalf("по паролю: %v", got)
	}
	other := e.client()
	expect(t, other.login(b.login, b.password), http.StatusOK, "")
	if got = mine(other); len(got) != 1 || got[linkB] == nil {
		t.Fatalf("другой сотрудник: %v", got)
	}
	if got = mine(adm); len(got) != 0 {
		t.Fatalf("у администратора нет своих назначений: %v", got)
	}
	expect(t, link.do(http.MethodPut, "/me/preferences", map[string]string{"lang": "kk"}), http.StatusNoContent, "")

	// Профиль на начальной странице — свой и по ссылке, и по паролю; у сотрудника организатора его нет (FR-AT-1).
	// Из реквизитов организатора тестируемому — только название для приветствия (решение 131).
	expect(t, adm.do(http.MethodPut, "/settings/organizer", map[string]string{"name": "ТОО «Организатор»", "requisites": "БИН 777"}),
		http.StatusOK, "")
	for _, c := range []*client{link, pass} {
		r = c.do(http.MethodGet, "/me/profile", nil)
		expect(t, r, http.StatusOK, "")
		if r.body["full_name"] != "Абаев "+tag || r.body["client_name"] != "Вход тестируемых "+tag ||
			r.body["position"] != "Бухгалтер" || r.body["department"] != nil ||
			r.body["organizer_name"] != "ТОО «Организатор»" || strings.Contains(string(r.raw), "БИН 777") {
			t.Fatalf("профиль: %v", r.body)
		}
	}
	expect(t, adm.do(http.MethodGet, "/me/profile", nil), http.StatusNotFound, "not_found")

	// Все остальные операции спецификации сессии по ссылке закрыты, в том числе будущие.
	allowed := map[string]bool{
		"POST /auth/login": true, "POST /auth/link": true, "POST /auth/logout": true,
		"GET /me": true, "PUT /me/preferences": true, "GET /me/assignments": true,
		"GET /me/profile": true,
		// Свои результаты: сессии по ссылке — только попытка ссылки (FR-RP-4, решение 116).
		"GET /me/results": true, "GET /me/results/export": true,
		// Свой сертификат — только попытки ссылки, остальное сервис не находит (решение 130).
		"GET /me/certificates/{certificateId}/pdf": true,
		// Прохождение своего назначения; чужое не отдаёт сам сервис (TestAttemptPassing).
		"POST /me/assignments/{assignmentId}/attempts": true, "GET /me/attempts/{attemptId}": true,
		"POST /me/attempts/{attemptId}/questions/{position}/issue":     true,
		"PUT /me/attempts/{attemptId}/questions/{position}/answer":     true,
		"POST /me/attempts/{attemptId}/questions/{position}/skip":      true,
		"PUT /me/attempts/{attemptId}/questions/{position}/flag":       true,
		"GET /me/attempts/{attemptId}/questions/{position}/images/{n}": true,
		"POST /me/attempts/{attemptId}/finish":                         true, "GET /me/attempts/{attemptId}/result": true,
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	checked := 0
	for path, item := range loadSpec(t).Paths.Map() {
		for method := range item.Operations() {
			if allowed[method+" "+path] {
				continue
			}
			req, _ := http.NewRequest(method, e.srv.URL+"/api/v1"+param.ReplaceAllString(path, "1"), nil)
			req.Header.Set("X-Requested-With", "fetch")
			req.Header.Set("Origin", e.srv.URL)
			res, err := link.http.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusForbidden {
				t.Errorf("%s %s: сессии по ссылке ответ %d", method, path, res.StatusCode)
			}
			checked++
		}
	}
	if checked < 50 {
		t.Fatalf("проверено операций: %d", checked)
	}

	// Начало и срок.
	exec(`UPDATE assignments SET starts_at = now() + interval '1 hour' WHERE id = $1`, linkA)
	_, r = enter(token)
	expect(t, r, http.StatusConflict, "link_not_started")
	if r.body["details"].(map[string]any)["time_zone"] != "Asia/Almaty" {
		t.Fatalf("когда откроется: %v", r.body)
	}
	if got = mine(pass); got[linkA]["state"] != "upcoming" {
		t.Fatalf("не открылось: %v", got[linkA])
	}
	exec(`UPDATE assignments SET starts_at = NULL, ends_at = now() - interval '1 minute' WHERE id = $1`, linkA)
	_, r = enter(token)
	expect(t, r, http.StatusConflict, "link_expired")
	if got = mine(pass); got[linkA]["state"] != "expired" {
		t.Fatalf("просрочено: %v", got[linkA])
	}
	exec(`UPDATE assignments SET ends_at = now() + interval '1 day' WHERE id = $1`, linkA)

	// Замена ссылки закрывает прежнюю вместе с открытой по ней сессией (FR-AS-6).
	r = adm.do(http.MethodPost, "/assignments/"+itoa(linkA)+"/link", nil)
	expect(t, r, http.StatusOK, "")
	next := tokenOf(r.body)
	expect(t, link.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "unauthenticated")
	_, r = enter(token)
	expect(t, r, http.StatusNotFound, "link_invalid")
	link, r = enter(next)
	expect(t, r, http.StatusOK, "")
	expect(t, pass.do(http.MethodGet, "/me", nil), http.StatusOK, "") // вход по паролю не задет

	// Отзыв назначения: сессии нет, из «Моих тестирований» пропало.
	expect(t, adm.do(http.MethodPost, "/assignments/revoke", map[string]any{"assignment_ids": []int64{linkA}}), http.StatusOK, "")
	expect(t, link.do(http.MethodGet, "/me/assignments", nil), http.StatusUnauthorized, "unauthenticated")
	_, r = enter(next)
	expect(t, r, http.StatusNotFound, "link_invalid")
	if got = mine(pass); len(got) != 1 || got[passwordA] == nil {
		t.Fatalf("после отзыва: %v", got)
	}

	// Заблокированный сотрудник по ссылке не входит.
	tokenB := tokenOf(created[1])
	exec(`UPDATE examinees SET is_active = false WHERE id = $1`, b.id)
	_, r = enter(tokenB)
	expect(t, r, http.StatusNotFound, "link_invalid")
	exec(`UPDATE examinees SET is_active = true WHERE id = $1`, b.id)

	// Использованная ссылка не открывается.
	exec(`INSERT INTO attempts (assignment_id, access_link_id, number, lang, status, started_at, deadline_at, finished_at,
		finish_reason, score, max_score, percent, passed)
		SELECT $1, id, 1, 'ru', 'finished', now(), now() + interval '1 hour', now(), 'user', 1, 1, 100, true
		FROM access_links WHERE assignment_id = $1`, linkB)
	_, r = enter(tokenB)
	expect(t, r, http.StatusNotFound, "link_invalid")
	if got = mine(other); got[linkB]["state"] != "finished" || got[linkB]["attempts_used"] != float64(1) {
		t.Fatalf("после попытки: %v", got[linkB])
	}
}
