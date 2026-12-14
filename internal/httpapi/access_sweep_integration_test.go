//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

// NFR-S-2, FR-RA-2, FR-ROLE-2: обход всех маршрутов API. Тестируемому не открывается ничего,
// кроме /me и входа; менеджеру другого клиента — ни один объект клиента А, ни по ID в пути,
// ни по ID в теле запроса, ни в списках. Новый маршрут попадает в обход сам: он берётся из роутера.
func TestAccessSweep(t *testing.T) {
	w := newAttemptWorld(t, 2)
	e, adm := w.e, w.adm
	ctx := context.Background()
	p0 := w.people[0]
	// Метка объектов клиента А: её не должно быть ни в одном ответе чужим.
	mark := "Закрытое" + unique()

	var clientA int64
	if err := e.pool.QueryRow(ctx, `SELECT client_id FROM projects WHERE id = $1`, w.project).Scan(&clientA); err != nil {
		t.Fatal(err)
	}
	w.exec(`UPDATE clients SET name = $2 WHERE id = $1`, clientA, mark+" клиент")
	w.exec(`UPDATE projects SET name = $2 WHERE id = $1`, w.project, mark+" проект")
	w.exec(`UPDATE users SET full_name = $2 WHERE id = $1`, p0.id, mark+" сотрудник")
	clientB := newClient(t, adm, "swb"+w.tag, "Другой клиент "+w.tag)

	// Материал клиента А: тема, вопрос с картинкой, импорт.
	topic := w.created(adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": clientA, "name": mark + " тема"}))
	img := w.created(adm.upload("client:"+itoa(clientA), "закрытое.png", pngFile(t)))
	question := w.created(adm.do(http.MethodPost, "/questions", map[string]any{
		"topic_id": topic, "type": "single", "text": mark + " вопрос", "image_ids": []int64{img},
		"options": []any{map[string]any{"text": "Да", "is_correct": true}, map[string]any{"text": "Нет", "is_correct": false}},
	}))
	software := w.created(adm.do(http.MethodPost, "/software", map[string]any{"name": "ПО обхода " + w.tag, "short_name": "ПО" + w.tag}))
	version := w.created(adm.do(http.MethodPost, "/software/"+itoa(software)+"/versions", map[string]any{"major": 1, "minor": 0, "release": 0}))
	r := adm.importUpload(map[string]string{
		"mode": "add", "owner_client_id": itoa(clientA), "topic_id": itoa(topic),
		"software_id": itoa(software), "version_from_id": itoa(version),
	}, "вопросы.xlsx", xlsxFile(t, importRow(mark+" импорт", 1, nil)))
	imp := w.created(r)

	// Тестирование с сертификатом, назначение, сданная попытка и сертификат.
	test := w.test(mark+" тестирование", "summary")
	expect(t, adm.do(http.MethodPut, "/tests/"+itoa(test)+"/certificates", map[string]any{"issue_certificate": true}), http.StatusOK, "")
	assignment, _ := w.assign(test, "password", p0)
	examinee := w.login(p0)
	attempt := passAttempt(t, examinee, assignment, true, false)
	var certificate, session int64
	if err := e.pool.QueryRow(ctx, `SELECT id FROM certificates WHERE attempt_id = $1`, attempt).Scan(&certificate); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT max(id) FROM auth_sessions WHERE user_id = $1`, p0.id).Scan(&session); err != nil {
		t.Fatal(err)
	}

	ids := map[string]int64{
		"clientId": clientA, "examineeId": p0.id, "projectId": w.project, "softwareId": software,
		"versionId": version, "topicId": topic, "questionId": question, "testId": test,
		"assignmentId": assignment, "attemptId": attempt, "imageId": img, "importId": imp,
		"certificateId": certificate, "userId": p0.id, "sessionId": session,
	}
	future := time.Now().AddDate(0, 0, 5).Format("2006-01-02T15:04")
	// Тела, в которых объекты клиента А передаются не в пути, а в JSON.
	bodies := map[string]any{
		"POST /assignments": map[string]any{
			"test_id": test, "examinee_ids": []int64{p0.id}, "time_zone": "Asia/Almaty",
			"access_method": "password", "ends_at": future,
		},
		"POST /assignments/extend":           map[string]any{"assignment_ids": []int64{assignment}, "ends_at": future, "time_zone": "Asia/Almaty"},
		"POST /assignments/revoke":           map[string]any{"assignment_ids": []int64{assignment}},
		"POST /assignments/extra-attempt":    map[string]any{"assignment_ids": []int64{assignment}},
		"POST /attempts/annul":               map[string]any{"attempt_ids": []int64{attempt}, "reason": "Проверка доступа"},
		"POST /attempts/{attemptId}/restore": map[string]any{"reason": "Проверка доступа"},
		"POST /questions/bulk":               map[string]any{"action": "deactivate", "ids": []int64{question}},
		"POST /questions/disable-impact":     map[string]any{"question_ids": []int64{question}, "client_id": clientA},
		"POST /tests/preview": map[string]any{
			"project_id": w.project, "rules": []any{map[string]any{"topic_id": topic, "include_subtopics": true, "question_count": 1}},
		},
		"POST /questions": map[string]any{
			"topic_id": topic, "type": "single", "text": "Чужой вопрос",
			"options": []any{map[string]any{"text": "Да", "is_correct": true}, map[string]any{"text": "Нет", "is_correct": false}},
		},
		"POST /topics":   map[string]any{"owner_client_id": clientA, "parent_id": topic, "name": "Чужая подтема"},
		"POST /projects": map[string]any{"client_id": clientA, "name": "Чужой проект"},
		"POST /tests": map[string]any{
			"project_id": w.project, "name": "Чужое тестирование", "name_kk": nil, "lang_ru": true, "lang_kk": false,
			"description": nil, "software_version_id": nil, "time_limit_sec": 600, "pass_mode": "percent",
			"pass_score": 50, "max_attempts": 1, "shuffle_questions": true, "shuffle_options": true,
			"result_visibility": "summary", "issue_certificate": false,
			"rules": []any{map[string]any{"topic_id": topic, "include_subtopics": true, "question_count": 1}},
		},
		// Корректные тела изменений: отказ должен прийти от проверки прав, а не от валидации.
		"PUT /clients/{clientId}":   map[string]any{"code": "x" + w.tag, "name": "Чужое имя", "is_active": false},
		"PUT /projects/{projectId}": map[string]any{"name": "Чужое имя", "description": nil, "is_active": false},
		"PUT /examinees/{examineeId}": map[string]any{
			"full_name": "Чужое имя", "email": nil, "personnel_no": nil, "is_active": false,
		},
		"POST /examinees/{examineeId}/job-history": map[string]any{"position": "Чужая должность", "department": nil, "valid_from": nil},
		"PUT /topics/{topicId}": map[string]any{
			"parent_id": nil, "name": "Чужое имя", "name_kk": nil, "description": nil, "is_active": false,
		},
		"PUT /questions/{questionId}": map[string]any{
			"topic_id": topic, "type": "single", "text": "Чужой текст", "is_active": false, "image_ids": []int64{},
			"options": []any{map[string]any{"text": "Да", "is_correct": true}, map[string]any{"text": "Нет", "is_correct": false}},
		},
		"PUT /software/{softwareId}":           map[string]any{"name": "Чужое ПО", "short_name": "ЧПО" + w.tag, "is_active": false},
		"POST /software/{softwareId}/versions": map[string]any{"major": 9, "minor": 9, "release": 0},
		"PUT /software-versions/{versionId}":   map[string]any{"is_active": false},
		"PUT /tests/{testId}/certificates":     map[string]any{"issue_certificate": false},
		"POST /tests/{testId}/copy":            map[string]any{"project_id": w.project},
		"POST /imports": multipartBody{fields: map[string]string{
			"mode": "add", "owner_client_id": itoa(clientA), "topic_id": itoa(topic),
			"software_id": itoa(software), "version_from_id": itoa(version),
		}, name: "вопросы.xlsx", file: xlsxFile(t, importRow("Чужой импорт", 1, nil))},
		"POST /images": multipartBody{query: "?owner=client:" + itoa(clientA), name: "чужое.png", file: pngFile(t)},
	}
	update := maps.Clone(bodies["POST /tests"].(map[string]any))
	delete(update, "project_id")
	bodies["PUT /tests/{testId}"] = update
	bodies["POST /me/assignments/{assignmentId}/attempts"] = map[string]any{"lang": "ru"}
	bodies["PUT /me/attempts/{attemptId}/questions/{position}/answer"] = map[string]any{"keys": []string{}, "seq": 100}
	bodies["PUT /me/attempts/{attemptId}/questions/{position}/flag"] = map[string]any{"flagged": true}
	bodies["POST /me/attempts/{attemptId}/questions/{position}/skip"] = map[string]any{"seq": 101}
	// Обязательные параметры запроса.
	queries := map[string]string{"GET /topics": "?owner=org"}

	// Маршруты из роутера: метод и шаблон пути без префикса /api/v1.
	type route struct{ method, pattern string }
	var routes []route
	err := chi.Walk(NewRouter(Deps{Logger: discardLogger()}).(chi.Routes),
		func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if p, ok := strings.CutPrefix(strings.TrimSuffix(pattern, "/"), "/api/v1"); ok {
				routes = append(routes, route{method, p})
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{(\w+)\}`)
	fill := func(pattern string) string {
		return param.ReplaceAllStringFunc(pattern, func(m string) string {
			name := m[1 : len(m)-1]
			if name == "position" || name == "n" {
				return "1"
			}
			id, ok := ids[name]
			if !ok {
				t.Fatalf("%s: нет объекта для {%s} — добавьте его в обход", pattern, name)
			}
			return itoa(id)
		})
	}
	// call — запрос мимо сверки со спецификацией: тела намеренно чужие и неполные.
	call := func(c *client, rt route) (int, []byte) {
		t.Helper()
		key := rt.method + " " + rt.pattern
		body, ok := bodies[key]
		if !ok {
			body = map[string]any{}
		}
		query := queries[key]
		var raw []byte
		ctype := "application/json"
		if mp, ok := body.(multipartBody); ok {
			var b bytes.Buffer
			mw := multipart.NewWriter(&b)
			for k, v := range mp.fields {
				_ = mw.WriteField(k, v)
			}
			part, _ := mw.CreateFormFile("file", mp.name)
			_, _ = part.Write(mp.file)
			_ = mw.Close()
			raw, ctype, query = b.Bytes(), mw.FormDataContentType(), mp.query
		} else if rt.method != http.MethodGet && rt.method != http.MethodDelete {
			raw, _ = json.Marshal(body)
		}
		req, _ := http.NewRequest(rt.method, e.srv.URL+"/api/v1"+fill(rt.pattern)+query, bytes.NewReader(raw))
		if raw != nil {
			req.Header.Set("Content-Type", ctype)
		}
		if rt.method != http.MethodGet {
			req.Header.Set("X-Requested-With", "fetch")
			req.Header.Set("Origin", e.srv.URL)
		}
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, data
	}
	denied := func(status int) bool { return status == http.StatusForbidden || status == http.StatusNotFound }

	// Тестируемый со своей полной сессией: всё, кроме /me и входа, — 403 или 404.
	// Валидация раньше проверки прав (400) тоже ошибка: с правильным телом запрос мог бы пройти.
	examineeOnly := []string{"/me", "/auth/"}
	for _, rt := range routes {
		if slices.ContainsFunc(examineeOnly, func(p string) bool { return strings.HasPrefix(rt.pattern, p) }) {
			continue
		}
		if status, data := call(examinee, rt); !denied(status) {
			t.Errorf("тестируемый: %s %s → %d %s", rt.method, rt.pattern, status, data)
		}
	}

	// Другой тестируемый того же клиента: чужие попытка, назначение и сертификат через /me
	// закрыты. Свои маршруты без ID (/me, /me/assignments) ему открыты — их не проверяем.
	sibling := w.login(w.people[1])
	for _, rt := range routes {
		if !strings.HasPrefix(rt.pattern, "/me/") || !param.MatchString(rt.pattern) {
			continue
		}
		if status, data := call(sibling, rt); !denied(status) || strings.Contains(string(data), mark) {
			t.Errorf("другой тестируемый: %s %s → %d %s", rt.method, rt.pattern, status, data)
		}
	}

	// Менеджер клиента Б: объекты клиента А закрыты. Справочник ПО общий, его не проверяем;
	// списки без ID проверяются ниже на утечку по метке.
	manager := e.staff(adm, []string{"manager"}, []int64{clientB})
	for _, rt := range routes {
		key := rt.method + " " + rt.pattern
		_, inBody := bodies[key]
		inPath := param.MatchString(rt.pattern)
		if strings.HasPrefix(rt.pattern, "/me") || strings.HasPrefix(rt.pattern, "/auth/") ||
			strings.Contains(rt.pattern, "{softwareId}") || strings.Contains(rt.pattern, "{versionId}") ||
			(!inPath && !inBody) {
			continue
		}
		status, data := call(manager, rt)
		if status < 300 || strings.Contains(string(data), mark) {
			t.Errorf("менеджер клиента Б: %s %s → %d %s", rt.method, rt.pattern, status, data)
		}
	}
	for _, path := range []string{
		"/clients", "/examinees", "/projects", "/topics?owner=client:" + itoa(clientA), "/questions?limit=200",
		"/questions?q=" + url.QueryEscape(mark), "/tests", "/assignments", "/attempts", "/certificates", "/imports",
		"/clients/" + itoa(clientB) + "/questions",
	} {
		status, data := call(manager, route{http.MethodGet, path})
		if strings.Contains(string(data), mark) {
			t.Errorf("менеджер клиента Б видит клиента А в %s → %d %s", path, status, data)
		}
	}

	// Ничего из запросов выше не изменило данных клиента А.
	for _, q := range []struct {
		sql string
		arg int64
	}{
		{`SELECT count(*) FROM clients WHERE id = $1 AND is_active`, clientA},
		{`SELECT count(*) FROM projects WHERE id = $1 AND is_active`, w.project},
		{`SELECT count(*) FROM users WHERE id = $1 AND is_active`, p0.id},
		{`SELECT count(*) FROM topics WHERE id = $1 AND is_active`, topic},
		{`SELECT count(*) FROM questions WHERE id = $1 AND is_active`, question},
		{`SELECT count(*) FROM tests WHERE id = $1 AND issue_certificate`, test},
		{`SELECT count(*) FROM attempts WHERE id = $1 AND annulled_at IS NULL`, attempt},
		{`SELECT count(*) FROM assignments WHERE id = $1 AND revoked_at IS NULL`, assignment},
	} {
		if w.count(q.sql, q.arg) != 1 {
			t.Errorf("запросы без прав изменили данные клиента А: %s", q.sql)
		}
	}
	if w.count(`SELECT count(*) FROM assignments x JOIN tests s ON s.id = x.test_id WHERE s.project_id = $1`, w.project) != 1 ||
		w.count(`SELECT count(*) FROM tests WHERE project_id = $1`, w.project) != 1 ||
		w.count(`SELECT count(*) FROM topics WHERE owner_client_id = $1`, clientA) != 1 {
		t.Error("запросы без прав создали объекты у клиента А")
	}
}

// multipartBody — тело загрузки файла для обхода маршрутов.
type multipartBody struct {
	query, name string
	fields      map[string]string
	file        []byte
}
