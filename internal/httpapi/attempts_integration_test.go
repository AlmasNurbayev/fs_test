//go:build integration

package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// attemptWorld — тестирование из трёх вопросов (баллы 1, 2 и 1, у третьего картинка) и
// сотрудники клиента, которые его проходят.
type attemptWorld struct {
	t       *testing.T
	e       *env
	adm     *client
	project int64
	topic   int64
	people  []attemptPerson
	tag     string
	// questions — ID вопросов банка по порядку создания.
	questions []int64
}

type attemptPerson struct {
	id              int64
	login, password string
}

func newAttemptWorld(t *testing.T, people int) *attemptWorld {
	return newAttemptWorldRate(t, people, 100_000)
}

// newAttemptWorldRate — то же с пределом запросов в секунду к попытке; 0 — по умолчанию.
func newAttemptWorldRate(t *testing.T, people, rate int) *attemptWorld {
	e := newEnvRate(t, rate)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	w := &attemptWorld{t: t, e: e, adm: adm, tag: unique()}
	own := newClient(t, adm, "att"+w.tag, "Прохождение "+w.tag)
	names := make([]map[string]any, people)
	for i := range names {
		names[i] = map[string]any{"full_name": fmt.Sprintf("Сотрудник%02d %s", i, w.tag)}
	}
	// Пачками по 20: в тесте нагрузки сотрудников сто, а хеш пароля считается на каждого.
	for batch := range slices.Chunk(names, 20) {
		r := adm.do(http.MethodPost, "/clients/"+itoa(own)+"/examinees/generate", map[string]any{"people": batch})
		expect(t, r, http.StatusCreated, "")
		for _, x := range r.body["items"].([]any) {
			m := x.(map[string]any)
			ex := m["examinee"].(map[string]any)
			w.people = append(w.people, attemptPerson{int64(ex["id"].(float64)), ex["login"].(string), m["password"].(string)})
		}
	}
	w.project = w.created(adm.do(http.MethodPost, "/projects", map[string]any{"client_id": own, "name": "Проект"}))
	w.topic = w.created(adm.do(http.MethodPost, "/topics", map[string]any{"name": "Прохождение " + w.tag}))
	img := w.created(adm.upload("org", "схема.png", pngFile(t)))
	option := func(text string, correct bool) map[string]any {
		return map[string]any{"text": text, "is_correct": correct}
	}
	for _, q := range []map[string]any{
		{"type": "single", "text": "Первый " + w.tag, "explanation": "Пояснение первого",
			"options": []any{option("П-да", true), option("П-нет", false), option("П-может", false)}},
		{"type": "multi", "weight": 2, "text": "Второй " + w.tag,
			"options": []any{option("В-раз", true), option("В-два", true), option("В-три", false)}},
		{"type": "single", "text": "Третий " + w.tag, "image_ids": []int64{img},
			"options": []any{option("Т-да", true), option("Т-нет", false)}},
	} {
		q["topic_id"] = w.topic
		w.questions = append(w.questions, w.created(adm.do(http.MethodPost, "/questions", q)))
	}
	return w
}

func (w *attemptWorld) created(r resp) int64 {
	w.t.Helper()
	expect(w.t, r, http.StatusCreated, "")
	return int64(r.body["id"].(float64))
}

func (w *attemptWorld) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.e.pool.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *attemptWorld) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// test публикует тестирование из всех трёх вопросов.
func (w *attemptWorld) test(name, visibility string) int64 {
	w.t.Helper()
	id := w.created(w.adm.do(http.MethodPost, "/tests", map[string]any{
		"project_id": w.project, "name": name, "name_kk": nil, "lang_ru": true, "lang_kk": false,
		"description": nil, "software_version_id": nil, "time_limit_sec": 1800,
		"pass_mode": "percent", "pass_score": 70, "max_attempts": 2, "shuffle_questions": true,
		"shuffle_options": true, "result_visibility": visibility, "issue_certificate": false,
		"rules": []any{map[string]any{"topic_id": w.topic, "include_subtopics": true, "question_count": 3}},
	}))
	expect(w.t, w.adm.do(http.MethodPost, "/tests/"+itoa(id)+"/publish", nil), http.StatusOK, "")
	return id
}

// assign назначает и возвращает ID назначения и токен ссылки, если она есть.
func (w *attemptWorld) assign(test int64, access string, person attemptPerson) (int64, string) {
	w.t.Helper()
	loc, err := time.LoadLocation("Asia/Almaty")
	if err != nil {
		w.t.Fatal(err)
	}
	r := w.adm.do(http.MethodPost, "/assignments", map[string]any{
		"test_id": test, "examinee_ids": []int64{person.id}, "time_zone": "Asia/Almaty", "access_method": access,
		"ends_at": time.Now().In(loc).AddDate(0, 0, 2).Format("2006-01-02T15:04"),
	})
	expect(w.t, r, http.StatusCreated, "")
	a := r.body["created"].([]any)[0].(map[string]any)
	token := ""
	if link, ok := a["link"].(map[string]any); ok {
		u, err := url.Parse(link["url"].(string))
		if err != nil {
			w.t.Fatal(err)
		}
		token = u.Fragment
	}
	return int64(a["id"].(float64)), token
}

func (w *attemptWorld) login(p attemptPerson) *client {
	w.t.Helper()
	c := w.e.client()
	expect(w.t, c.login(p.login, p.password), http.StatusOK, "")
	c.changePassword(p.password, "Tester-"+w.tag+"-pass")
	return c
}

func (w *attemptWorld) byLink(token string) *client {
	w.t.Helper()
	c := w.e.client()
	expect(w.t, c.do(http.MethodPost, "/auth/link", map[string]string{"token": token}), http.StatusOK, "")
	return c
}

func start(c *client, assignment int64) resp {
	return c.do(http.MethodPost, "/me/assignments/"+itoa(assignment)+"/attempts", map[string]string{"lang": "ru"})
}

func attemptURL(id int64, rest string) string { return "/me/attempts/" + itoa(id) + rest }

func questionURL(id int64, position int, rest string) string {
	return attemptURL(id, fmt.Sprintf("/questions/%d/%s", position, rest))
}

// issued — выданный вопрос: ключи по текстам вариантов.
type issued struct {
	position int
	text     string
	keys     map[string]string
	images   int
}

// secrets — то, чего не должно быть в ответах тестируемому до конца попытки (FR-AC-4).
var secrets = []string{"correct", "explanation", "Пояснение", "weight", "score", "question_id", "option_id", "image_id", "passed"}

func noSecrets(t *testing.T, r resp) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(string(r.raw), s) {
			t.Fatalf("в ответе есть %q: %s", s, r.raw)
		}
	}
}

func issue(t *testing.T, c *client, attempt int64, position int) issued {
	t.Helper()
	r := c.do(http.MethodPost, questionURL(attempt, position, "issue"), nil)
	expect(t, r, http.StatusOK, "")
	noSecrets(t, r)
	q := issued{position: position, text: r.body["text"].(string), keys: map[string]string{}, images: len(r.body["images"].([]any))}
	for _, x := range r.body["options"].([]any) {
		o := x.(map[string]any)
		q.keys[o["text"].(string)] = o["key"].(string)
	}
	return q
}

func answer(c *client, attempt int64, position, seq int, keys ...string) resp {
	return c.do(http.MethodPut, questionURL(attempt, position, "answer"),
		map[string]any{"keys": append([]string{}, keys...), "seq": seq})
}

// right отвечает на вопрос верно.
func (q issued) right() []string {
	var out []string
	for text, key := range q.keys {
		switch text {
		case "П-да", "В-раз", "В-два", "Т-да":
			out = append(out, key)
		}
	}
	return out
}

func (q issued) prefix(p string) bool { return strings.HasPrefix(q.text, p) }

// FR-AT-4, FR-AC-1…8, FR-SC-1…6, FR-T-10: прохождение и попытки обойти интерфейс.
func TestAttemptPassing(t *testing.T) {
	w := newAttemptWorld(t, 2)
	a, b := w.people[0], w.people[1]
	test := w.test("Прохождение", "review_with_answers")
	mine, _ := w.assign(test, "password", a)
	theirs, _ := w.assign(test, "password", b)
	c, other := w.login(a), w.login(b)

	// Чужое назначение не начать, неподходящий язык не выбрать.
	expect(t, start(c, theirs), http.StatusNotFound, "not_found")
	r := c.do(http.MethodPost, "/me/assignments/"+itoa(mine)+"/attempts", map[string]string{"lang": "kk"})
	expect(t, r, http.StatusUnprocessableEntity, "validation_failed")

	// FR-AC-7: двойной клик и скрипт — не больше одной попытки.
	var (
		wg      sync.WaitGroup
		results = make([]resp, 6)
	)
	for i := range results {
		wg.Go(func() { results[i] = start(c, mine) })
	}
	wg.Wait()
	created := 0
	var attempt int64
	for _, r := range results {
		if r.status == http.StatusCreated {
			created++
			attempt = int64(r.body["id"].(float64))
		}
	}
	if created != 1 || w.count(`SELECT count(*) FROM attempts WHERE assignment_id = $1`, mine) != 1 {
		t.Fatalf("параллельный старт: создано %d", created)
	}
	for _, r := range results {
		if r.status != http.StatusCreated && (r.status != http.StatusOK || int64(r.body["id"].(float64)) != attempt) {
			t.Fatalf("повторный старт: %d %s", r.status, r.raw)
		}
	}
	// Вопросы отмечены использованными и больше не правятся (FR-Q-7).
	if n := w.count(`SELECT count(DISTINCT question_id) FROM attempt_questions WHERE question_id = ANY($1)`, w.questions); n != 3 {
		t.Fatalf("использованных вопросов: %d", n)
	}

	// FR-AC-1: состояние — только позиции и статусы.
	r = c.do(http.MethodGet, attemptURL(attempt, ""), nil)
	expect(t, r, http.StatusOK, "")
	noSecrets(t, r)
	for _, s := range []string{"Первый", "Второй", "Третий", "П-да", "options"} {
		if strings.Contains(string(r.raw), s) {
			t.Fatalf("содержимое до выдачи: %s", r.raw)
		}
	}
	deadline, _ := time.Parse(time.RFC3339, r.body["deadline_at"].(string))
	if left := time.Until(deadline); left < 29*time.Minute || left > 31*time.Minute {
		t.Fatalf("дедлайн: %v", left)
	}

	// Чужая попытка не видна никаким запросом.
	for _, x := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, attemptURL(attempt, ""), nil},
		{http.MethodPost, questionURL(attempt, 1, "issue"), nil},
		{http.MethodPut, questionURL(attempt, 1, "answer"), map[string]any{"keys": []string{}, "seq": 1}},
		{http.MethodPost, questionURL(attempt, 1, "skip"), map[string]any{"seq": 1}},
		{http.MethodPut, questionURL(attempt, 1, "flag"), map[string]any{"flagged": true}},
		{http.MethodGet, questionURL(attempt, 1, "images/1"), nil},
		{http.MethodPost, attemptURL(attempt, "/finish"), nil},
		{http.MethodGet, attemptURL(attempt, "/result"), nil},
	} {
		for _, who := range []*client{other, w.adm} {
			expect(t, who.do(x.method, x.path, x.body), http.StatusNotFound, "not_found")
		}
	}

	// FR-AC-2: на невыданный вопрос не ответить; FR-AC-8: и картинку его не получить.
	expect(t, answer(c, attempt, 1, 1), http.StatusConflict, "question_not_issued")
	expect(t, c.do(http.MethodPut, questionURL(attempt, 1, "flag"), map[string]any{"flagged": true}),
		http.StatusConflict, "question_not_issued")
	for pos := 1; pos <= 3; pos++ {
		expect(t, c.do(http.MethodGet, questionURL(attempt, pos, "images/1"), nil), http.StatusNotFound, "not_found")
	}
	expect(t, c.do(http.MethodPost, questionURL(attempt, 4, "issue"), nil), http.StatusNotFound, "not_found")
	expect(t, c.do(http.MethodGet, attemptURL(attempt, "/result"), nil), http.StatusConflict, "attempt_in_progress")

	byText := map[string]issued{}
	for pos := 1; pos <= 3; pos++ {
		q := issue(t, c, attempt, pos)
		byText[string([]rune(q.text)[:6])] = q
	}
	first, second, third := byText["Первый"], byText["Второй"], byText["Третий"]
	if !first.prefix("Первый") || !second.prefix("Второй") || !third.prefix("Третий") || third.images != 1 {
		t.Fatalf("вопросы: %v", byText)
	}
	r = c.do(http.MethodGet, questionURL(attempt, third.position, "images/1"), nil)
	expect(t, r, http.StatusOK, "")
	if r.header.Get("Cache-Control") != "no-store" || r.header.Get("Content-Type") != "image/png" {
		t.Fatalf("картинка: %v", r.header)
	}
	expect(t, c.do(http.MethodGet, questionURL(attempt, third.position, "images/2"), nil), http.StatusNotFound, "not_found")

	// FR-AC-4: ключи — только свои для вопроса, у одиночного выбора не больше одного.
	expect(t, answer(c, attempt, first.position, 1, second.keys["В-раз"]), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, answer(c, attempt, first.position, 1, first.keys["П-да"], first.keys["П-нет"]),
		http.StatusUnprocessableEntity, "validation_failed")

	// FR-AC-5: повтор и опоздавший запрос не переписывают новый ответ.
	saved := func(r resp, status string, seq int, keys ...string) {
		t.Helper()
		expect(t, r, http.StatusOK, "")
		noSecrets(t, r)
		var got []string
		for _, k := range r.body["selected_keys"].([]any) {
			got = append(got, k.(string))
		}
		slices.Sort(got)
		slices.Sort(keys)
		if r.body["status"] != status || r.body["last_seq"] != float64(seq) || !slices.Equal(got, keys) {
			t.Fatalf("ответ: %s; ждали %s %d %v", r.raw, status, seq, keys)
		}
	}
	saved(answer(c, attempt, first.position, 5, first.keys["П-нет"]), "answered", 5, first.keys["П-нет"])
	saved(answer(c, attempt, first.position, 5, first.keys["П-да"]), "answered", 5, first.keys["П-нет"])
	saved(answer(c, attempt, first.position, 3, first.keys["П-да"]), "answered", 5, first.keys["П-нет"])
	saved(c.do(http.MethodPost, questionURL(attempt, first.position, "skip"), map[string]any{"seq": 6}), "skipped", 6)
	saved(answer(c, attempt, first.position, 7, first.keys["П-да"]), "answered", 7, first.keys["П-да"])
	// Множественный выбор: не все правильные — ноль (FR-SC-2).
	saved(answer(c, attempt, second.position, 8, second.keys["В-раз"]), "answered", 8, second.keys["В-раз"])
	// Пустой ответ снимает ответ.
	saved(answer(c, attempt, third.position, 9, third.keys["Т-да"]), "answered", 9, third.keys["Т-да"])
	saved(answer(c, attempt, third.position, 10), "skipped", 10)
	r = c.do(http.MethodPut, questionURL(attempt, third.position, "flag"), map[string]any{"flagged": true})
	saved(r, "skipped", 10)
	r = c.do(http.MethodGet, attemptURL(attempt, ""), nil)
	if r.body["last_seq"] != float64(10) {
		t.Fatalf("last_seq: %s", r.raw)
	}
	// Повторное открытие показывает сохранённый ответ и пишется отдельным событием.
	r = c.do(http.MethodPost, questionURL(attempt, first.position, "issue"), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["selected_keys"].([]any)[0] != first.keys["П-да"] {
		t.Fatalf("сохранённый ответ: %s", r.raw)
	}

	// Завершение: повтор не меняет, ничего больше не принимается (FR-AC-6).
	r = c.do(http.MethodPost, attemptURL(attempt, "/finish"), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["status"] != "finished" || r.body["finish_reason"] != "user" {
		t.Fatalf("завершение: %s", r.raw)
	}
	noSecrets(t, r)
	finished := r.body["finished_at"]
	r = c.do(http.MethodPost, attemptURL(attempt, "/finish"), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["finished_at"] != finished {
		t.Fatalf("повторное завершение: %s", r.raw)
	}
	expect(t, answer(c, attempt, first.position, 20, first.keys["П-нет"]), http.StatusConflict, "attempt_finished")
	expect(t, c.do(http.MethodPost, questionURL(attempt, 1, "skip"), map[string]any{"seq": 21}), http.StatusConflict, "attempt_finished")
	expect(t, c.do(http.MethodPost, questionURL(attempt, 1, "issue"), nil), http.StatusConflict, "attempt_finished")
	expect(t, c.do(http.MethodGet, questionURL(attempt, third.position, "images/1"), nil), http.StatusNotFound, "not_found")

	// Итог (FR-SC-5): 1 из 4 баллов; в разборе — два неверных вопроса с правильными.
	r = c.do(http.MethodGet, attemptURL(attempt, "/result"), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["score"] != float64(1) || r.body["max_score"] != float64(4) || r.body["percent"] != float64(25) ||
		r.body["passed"] != false || len(r.body["mistakes"].([]any)) != 2 {
		t.Fatalf("результат: %s", r.raw)
	}
	for _, x := range r.body["mistakes"].([]any) {
		m := x.(map[string]any)
		if _, ok := m["options"].([]any)[0].(map[string]any)["correct"]; !ok {
			t.Fatalf("правильные ответы не показаны: %s", r.raw)
		}
	}

	// Журнал (FR-AC-9): выданы 3, повторное открытие 1, ответов 5, пропуск 1.
	for event, want := range map[string]int{"start": 1, "issue": 3, "reopen": 1, "answer": 5, "skip": 1, "flag": 1, "finish": 1} {
		got := w.count(`SELECT count(*) FROM attempt_events WHERE attempt_id = $1 AND type = $2
			AND session_id IS NOT NULL AND ip IS NOT NULL`, attempt, event)
		if got != want {
			t.Errorf("событий %s: %d, ждали %d", event, got, want)
		}
	}

	// Вторая попытка — новые ключи; всё верно — сдано; третьей нет.
	r = start(c, mine)
	expect(t, r, http.StatusCreated, "")
	second2 := int64(r.body["id"].(float64))
	if r.body["number"] != float64(2) {
		t.Fatalf("номер: %s", r.raw)
	}
	for pos := 1; pos <= 3; pos++ {
		q := issue(t, c, second2, pos)
		for _, k := range q.keys {
			for _, old := range byText {
				for _, was := range old.keys {
					if k == was {
						t.Fatalf("ключ повторился: %s", k)
					}
				}
			}
		}
		expect(t, answer(c, second2, pos, pos, q.right()...), http.StatusOK, "")
	}
	expect(t, c.do(http.MethodPost, attemptURL(second2, "/finish"), nil), http.StatusOK, "")
	r = c.do(http.MethodGet, attemptURL(second2, "/result"), nil)
	// Разбор без ошибок — пустой список, а не его отсутствие: экран пишет «Ошибок нет».
	if m, ok := r.body["mistakes"].([]any); r.body["percent"] != float64(100) || r.body["passed"] != true || !ok || len(m) != 0 {
		t.Fatalf("всё верно: %s", r.raw)
	}
	expect(t, start(c, mine), http.StatusConflict, "no_attempts_left")

	// FR-T-10: что видно, решает настройка; невыданные вопросы в разбор не попадают.
	for visibility, check := range map[string]func(r resp) bool{
		"none": func(r resp) bool {
			return r.body["score"] == nil && r.body["passed"] == nil && r.body["mistakes"] == nil
		},
		"summary": func(r resp) bool { return r.body["score"] == float64(0) && r.body["mistakes"] == nil },
		"review": func(r resp) bool {
			m := r.body["mistakes"].([]any)
			return len(m) == 1 && !strings.Contains(string(r.raw), `"correct"`)
		},
	} {
		id, _ := w.assign(w.test("Видимость "+visibility, visibility), "password", a)
		r = start(c, id)
		expect(t, r, http.StatusCreated, "")
		x := int64(r.body["id"].(float64))
		issue(t, c, x, 1)
		expect(t, c.do(http.MethodPost, attemptURL(x, "/finish"), nil), http.StatusOK, "")
		r = c.do(http.MethodGet, attemptURL(x, "/result"), nil)
		expect(t, r, http.StatusOK, "")
		if !check(r) {
			t.Fatalf("%s: %s", visibility, r.raw)
		}
	}
}

// FR-AC-3, FR-AT-6, FR-AS-4, FR-AS-6, FR-AS-7, решения 94–96: время, отзыв и ссылки.
func TestAttemptTimeAndLinks(t *testing.T) {
	w := newAttemptWorld(t, 4)
	test := w.test("Время", "summary")
	ctx := context.Background()
	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	// late сдвигает попытку в прошлое: дедлайн был ago назад.
	late := func(attempt int64, ago time.Duration) {
		w.exec(`UPDATE attempts SET started_at = now() - interval '1 hour', deadline_at = now() - $2::interval WHERE id = $1`,
			attempt, ago)
	}
	reason := func(attempt int64) string {
		t.Helper()
		var s string
		if err := w.e.pool.QueryRow(ctx, `SELECT coalesce(finish_reason, '') FROM attempts WHERE id = $1`, attempt).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Дедлайн: с допуском принимается, после — отклоняется и попытка закрывается.
	a, _ := w.assign(test, "password", w.people[0])
	c := w.login(w.people[0])
	x := id(start(c, a))
	q := issue(t, c, x, 1)
	late(x, time.Second)
	expect(t, answer(c, x, 1, 1, q.right()...), http.StatusOK, "")
	late(x, time.Minute)
	expect(t, answer(c, x, 1, 2), http.StatusConflict, "attempt_finished")
	if reason(x) != "timeout" || w.count(`SELECT count(*) FROM attempts WHERE id = $1 AND finished_at = deadline_at AND score > 0`, x) != 1 {
		t.Fatalf("по времени: %q", reason(x))
	}
	// Закрытая вкладка: попытку завершает фоновая задача.
	y := id(start(c, a))
	late(y, time.Minute)
	if n, err := w.e.attempts.FinishOverdue(ctx); err != nil || n < 1 {
		t.Fatalf("фоновое завершение: %d %v", n, err)
	}
	if reason(y) != "timeout" || w.count(`SELECT count(*) FROM attempt_events WHERE attempt_id = $1 AND type = 'timeout'`, y) != 1 {
		t.Fatalf("фоном: %q", reason(y))
	}

	// «Начать» у просроченной не открывает следующую молча.
	b, _ := w.assign(test, "password", w.people[1])
	d := w.login(w.people[1])
	x = id(start(d, b))
	late(x, time.Minute)
	r := start(d, b)
	expect(t, r, http.StatusOK, "")
	if r.body["status"] != "finished" || w.count(`SELECT count(*) FROM attempts WHERE assignment_id = $1`, b) != 1 {
		t.Fatalf("старт у просроченной: %s", r.raw)
	}

	// Продление сдвигает дедлайн идущей попытки; отзыв её завершает (FR-AS-6, FR-AS-7).
	y = id(start(d, b))
	w.exec(`UPDATE attempts SET deadline_at = now() + interval '1 minute' WHERE id = $1`, y)
	expect(t, w.adm.do(http.MethodPost, "/assignments/extend", map[string]any{
		"assignment_ids": []int64{b}, "time_zone": "UTC", "ends_at": time.Now().UTC().AddDate(0, 0, 10).Format("2006-01-02T15:04"),
	}), http.StatusOK, "")
	if w.count(`SELECT count(*) FROM attempts WHERE id = $1 AND deadline_at = started_at + interval '30 minutes'`, y) != 1 {
		t.Fatal("дедлайн не пересчитан")
	}
	issue(t, d, y, 1)
	expect(t, w.adm.do(http.MethodPost, "/assignments/revoke", map[string]any{"assignment_ids": []int64{b}}), http.StatusOK, "")
	if reason(y) != "admin" {
		t.Fatalf("отзыв: %q", reason(y))
	}
	expect(t, answer(d, y, 1, 1), http.StatusConflict, "attempt_finished")
	expect(t, d.do(http.MethodGet, attemptURL(y, "/result"), nil), http.StatusNotFound, "not_found")
	expect(t, start(d, b), http.StatusNotFound, "not_found")

	// Ссылка: одна попытка, после неё — токен стёрт, вход закрыт, результат ещё виден.
	person := w.people[2]
	l, token := w.assign(test, "link", person)
	linked := w.byLink(token)
	expires := func() time.Duration {
		t.Helper()
		var at time.Time
		if err := w.e.pool.QueryRow(ctx, `SELECT max(s.expires_at) FROM auth_sessions s
			JOIN access_links k ON k.id = s.access_link_id WHERE k.assignment_id = $1 AND s.revoked_at IS NULL`, l).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return time.Until(at)
	}
	x = id(start(linked, l))
	if left := expires(); left < 24*time.Hour+29*time.Minute || left > 24*time.Hour+31*time.Minute {
		t.Fatalf("сессия во время попытки: %v", left) // дедлайн + 24 часа (решение 119)
	}
	r = linked.do(http.MethodGet, "/me/assignments", nil)
	if r.body["items"].([]any)[0].(map[string]any)["attempt_id"] != float64(x) {
		t.Fatalf("attempt_id: %s", r.raw)
	}
	// По той же ссылке можно вернуться и продолжить (FR-AS-4).
	again := w.byLink(token)
	r = start(again, l)
	expect(t, r, http.StatusOK, "")
	if int64(r.body["id"].(float64)) != x {
		t.Fatalf("продолжение: %s", r.raw)
	}
	expect(t, linked.do(http.MethodPost, attemptURL(x, "/finish"), nil), http.StatusOK, "")
	if left := expires(); left < 24*time.Hour-time.Minute || left > 24*time.Hour+time.Minute {
		t.Fatalf("сессия после попытки: %v", left) // завершение + 24 часа (решение 119)
	}
	if w.count(`SELECT count(*) FROM access_links WHERE assignment_id = $1 AND token IS NULL AND revoked_at IS NULL`, l) != 1 {
		t.Fatal("токен использованной ссылки не стёрт")
	}
	expect(t, w.e.client().do(http.MethodPost, "/auth/link", map[string]string{"token": token}), http.StatusNotFound, "link_invalid")
	expect(t, linked.do(http.MethodGet, attemptURL(x, "/result"), nil), http.StatusOK, "")
	expect(t, start(linked, l), http.StatusNotFound, "link_invalid")
	// Решение 119: после попытки сессия по ссылке не гаснет от бездействия (по умолчанию 8 часов).
	w.exec(`UPDATE auth_sessions SET last_seen_at = now() - interval '20 hours'
		WHERE access_link_id IN (SELECT id FROM access_links WHERE assignment_id = $1)`, l)
	expect(t, linked.do(http.MethodGet, attemptURL(x, "/result"), nil), http.StatusOK, "")

	// Дополнительная попытка: прежняя сессия не начнёт её и не увидит новую.
	expect(t, w.adm.do(http.MethodPost, "/assignments/extra-attempt", map[string]any{"assignment_ids": []int64{l}}), http.StatusOK, "")
	expect(t, linked.do(http.MethodGet, "/me", nil), http.StatusOK, "")
	expect(t, start(linked, l), http.StatusNotFound, "link_invalid")
	// Новую начинаем под паролем: ссылка перестаёт действовать (решение 95).
	var fresh string
	if err := w.e.pool.QueryRow(ctx, `SELECT token FROM access_links WHERE assignment_id = $1 AND token IS NOT NULL`, l).Scan(&fresh); err != nil {
		t.Fatal(err)
	}
	byNew := w.byLink(fresh)
	pass := w.login(person)
	y = id(start(pass, l))
	expect(t, byNew.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "unauthenticated")
	expect(t, w.e.client().do(http.MethodPost, "/auth/link", map[string]string{"token": fresh}), http.StatusNotFound, "link_invalid")
	expect(t, linked.do(http.MethodGet, attemptURL(y, ""), nil), http.StatusUnauthorized, "unauthenticated")

	// Вопросы отключили после назначения (FR-T-4): начать нельзя, менеджер видит причину.
	m, _ := w.assign(test, "password", w.people[3])
	last := w.login(w.people[3])
	w.exec(`UPDATE questions SET is_active = false WHERE id = $1`, w.questions[0])
	expect(t, start(last, m), http.StatusConflict, "questions_unavailable")
	r = w.adm.do(http.MethodGet, "/assignments?test_id="+itoa(test), nil)
	expect(t, r, http.StatusOK, "")
	found := false
	for _, v := range r.body["items"].([]any) {
		item := v.(map[string]any)
		if int64(item["id"].(float64)) == m {
			found = item["questions_short"] == true
		}
	}
	if !found || w.count(`SELECT count(*) FROM attempts WHERE assignment_id = $1`, m) != 0 {
		t.Fatalf("нехватка вопросов: %s", r.raw)
	}
}
