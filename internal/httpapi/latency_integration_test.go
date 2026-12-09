//go:build integration

package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"sync"
	"testing"
	"time"
)

// FR-AC-10: частота запросов к одной попытке ограничена — сверх лимита 429 с Retry-After,
// ответ по спецификации; соседняя попытка и другой пользователь не страдают.
func TestAttemptRateLimitHTTP(t *testing.T) {
	w := newAttemptWorldRate(t, 2, 0)
	a, b := w.people[0], w.people[1]
	test := w.test("Лимит частоты", "none")
	mine, _ := w.assign(test, "password", a)
	theirs, _ := w.assign(test, "password", b)
	c, other := w.login(a), w.login(b)

	r := start(c, mine)
	expect(t, r, http.StatusCreated, "")
	attempt := int64(r.body["id"].(float64))
	r = start(other, theirs)
	expect(t, r, http.StatusCreated, "")
	otherAttempt := int64(r.body["id"].(float64))

	// Скрипт жмёт без пауз: быстрее 10 запросов в секунду часть запросов отклоняется.
	limited, ok := 0, 0
	for i := 0; i < 60; i++ {
		r := c.do(http.MethodGet, attemptURL(attempt, ""), nil)
		switch r.status {
		case http.StatusOK:
			ok++
		case http.StatusTooManyRequests:
			limited++
			if r.header.Get("Retry-After") != "1" || r.code() != "too_many_requests" {
				t.Fatalf("429: Retry-After=%q, ответ %s", r.header.Get("Retry-After"), r.raw)
			}
		default:
			t.Fatalf("запрос %d: %d %s", i, r.status, r.raw)
		}
	}
	if limited == 0 || ok == 0 || ok > 25 {
		t.Fatalf("из 60 быстрых запросов принято %d, отклонено %d", ok, limited)
	}
	// Отклонённый запрос ничего не записывает: выдача вопроса под лимитом не меняет базу.
	n := w.count(`SELECT count(*) FROM attempt_events WHERE attempt_id = $1 AND type = 'issue'`, attempt)
	if r := c.do(http.MethodPost, questionURL(attempt, 1, "issue"), nil); r.status == http.StatusTooManyRequests {
		if after := w.count(`SELECT count(*) FROM attempt_events WHERE attempt_id = $1 AND type = 'issue'`, attempt); after != n {
			t.Fatalf("429 записал событие: было %d, стало %d", n, after)
		}
	}
	// Другой пользователь не заблокирован; чужой номер попытки не блокирует владельца.
	expect(t, other.do(http.MethodGet, attemptURL(otherAttempt, ""), nil), http.StatusOK, "")
	for i := 0; i < 30; i++ {
		other.do(http.MethodGet, attemptURL(attempt, ""), nil) // 404 от сервиса или 429: на счётчик владельца не влияет
	}
	time.Sleep(1100 * time.Millisecond)
	expect(t, c.do(http.MethodGet, attemptURL(attempt, ""), nil), http.StatusOK, "")
	// Окно прошло — работа продолжается.
	issue(t, c, attempt, 1)
}

// perfClient — клиент для замеров: один запрос без сверки со спецификацией (она сама занимает время) и без t.Fatal:
// вызывается из горутин.
type perfClient struct {
	http *http.Client
	base string
}

func (p *perfClient) call(method, path string, body any) (status int, took time.Duration, data []byte, err error) {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, p.base+"/api/v1"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		req.Header.Set("X-Requested-With", "fetch")
		req.Header.Set("Origin", p.base)
	}
	t0 := time.Now()
	res, err := p.http.Do(req)
	if err != nil {
		return 0, 0, nil, err
	}
	defer res.Body.Close()
	data, err = io.ReadAll(res.Body)
	return res.StatusCode, time.Since(t0), data, err
}

func percentile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := slices.Clone(d)
	slices.Sort(s)
	return s[min(len(s)-1, int(float64(len(s))*p))]
}

// NFR-P-1…P-3: 100 тестируемых одновременно, тема в полторы тысячи вопросов. Выдача вопроса,
// ответ и пропуск — p95 < 200 мс, старт со случайным отбором — p95 < 500 мс. Группа начинает
// в течение двух секунд. Если все 100 нажмут «Начать» в один и тот же миг, старты встают в очередь
// к базе: на замерах p95 — около 0,4–0,6 с при одиночном старте в 20 мс; норма такого пика не задаёт.
func TestAttemptLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("нагрузочная проверка, пропущена с -short")
	}
	const (
		users     = 100 // NFR-P-1
		perBase   = 500
		questions = 20
		think     = 120 * time.Millisecond // пауза между действиями: человеку хватает меньше 10 запросов в секунду
		spread    = 2 * time.Second        // за сколько секунд группа открывает тестирование
	)
	w := newAttemptWorldRate(t, users, 0)

	// Банк: копии трёх исходных вопросов с вариантами в той же теме.
	w.exec(`WITH ins AS (
		INSERT INTO questions (topic_id, owner_client_id, type, text, weight, explanation)
		SELECT q.topic_id, q.owner_client_id, q.type, q.text || ' #' || g, q.weight, q.explanation
		FROM questions q, generate_series(1, $2::int) g WHERE q.id = ANY($1)
		RETURNING id, text)
	INSERT INTO answer_options (question_id, position, text, is_correct)
	SELECT ins.id, o.position, o.text, o.is_correct
	FROM ins JOIN questions b ON b.id = ANY($1) AND ins.text LIKE b.text || ' #%'
	JOIN answer_options o ON o.question_id = b.id`, w.questions, perBase)
	// После массовой загрузки планировщику нужна статистика, как её даёт autovacuum на живой базе.
	w.exec(`ANALYZE questions`)
	w.exec(`ANALYZE answer_options`)
	bank := w.count(`SELECT count(*) FROM questions WHERE topic_id = $1`, w.topic)
	if bank < 3*perBase {
		t.Fatalf("в банке %d вопросов", bank)
	}

	test := w.created(w.adm.do(http.MethodPost, "/tests", map[string]any{
		"project_id": w.project, "name": "Нагрузка", "name_kk": nil, "lang_ru": true, "lang_kk": false,
		"description": nil, "software_version_id": nil, "time_limit_sec": 1800,
		"pass_mode": "percent", "pass_score": 70, "max_attempts": 1, "shuffle_questions": true,
		"shuffle_options": true, "result_visibility": "summary", "issue_certificate": false,
		"rules": []any{map[string]any{"topic_id": w.topic, "include_subtopics": true, "question_count": questions}},
	}))
	expect(t, w.adm.do(http.MethodPost, "/tests/"+itoa(test)+"/publish", nil), http.StatusOK, "")

	ids := make([]int64, len(w.people))
	for i, p := range w.people {
		ids[i] = p.id
	}
	loc := time.FixedZone("Almaty", 5*3600)
	r := w.adm.do(http.MethodPost, "/assignments", map[string]any{
		"test_id": test, "examinee_ids": ids, "time_zone": "Asia/Almaty", "access_method": "link",
		"ends_at": time.Now().In(loc).AddDate(0, 0, 2).Format("2006-01-02T15:04"),
	})
	expect(t, r, http.StatusCreated, "")
	type user struct {
		pc         *perfClient
		assignment int64
	}
	var us []user
	for _, x := range r.body["created"].([]any) {
		m := x.(map[string]any)
		u := user{assignment: int64(m["id"].(float64))}
		jar, _ := cookiejar.New(nil)
		u.pc = &perfClient{http: &http.Client{Jar: jar}, base: w.e.srv.URL}
		token := m["link"].(map[string]any)["url"].(string)
		token = token[len(token)-43:] // токен — фрагмент ссылки, 32 байта в base64url
		if st, _, data, err := u.pc.call(http.MethodPost, "/auth/link", map[string]string{"token": token}); err != nil || st != http.StatusOK {
			t.Fatalf("вход по ссылке: %d %v %s", st, err, data)
		}
		us = append(us, u)
	}
	if len(us) != users {
		t.Fatalf("назначений %d", len(us))
	}

	// Для сравнения: несколько стартов по очереди, без нагрузки.
	const alone = 5
	var solo []time.Duration
	for _, u := range us[:alone] {
		st, took, data, err := u.pc.call(http.MethodPost, "/me/assignments/"+itoa(u.assignment)+"/attempts", map[string]string{"lang": "ru"})
		if err != nil || st != http.StatusCreated {
			t.Fatalf("одиночный старт: %d %v %s", st, err, data)
		}
		solo = append(solo, took)
	}
	t.Logf("одиночный старт без нагрузки: p50=%v max=%v", percentile(solo, 0.5), percentile(solo, 1))
	us = us[alone:]

	var (
		mu              sync.Mutex
		starts, actions []time.Duration
		fails           []string
		wg              sync.WaitGroup
		begin           = make(chan struct{})
		record          = func(dst *[]time.Duration, d time.Duration) { mu.Lock(); *dst = append(*dst, d); mu.Unlock() }
		fail            = func(format string, args ...any) {
			mu.Lock()
			fails = append(fails, fmt.Sprintf(format, args...))
			mu.Unlock()
		}
	)
	for _, u := range us {
		wg.Go(func() {
			<-begin
			// Тестируемые жмут «Начать» не в один и тот же миг, а в течение пары секунд.
			time.Sleep(time.Duration(rand.Int64N(int64(spread))))
			st, took, data, err := u.pc.call(http.MethodPost, "/me/assignments/"+itoa(u.assignment)+"/attempts", map[string]string{"lang": "ru"})
			if err != nil || st != http.StatusCreated {
				fail("старт: %d %v %s", st, err, data)
				return
			}
			record(&starts, took)
			var a struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(data, &a)
			// Каждое действие — по ходу экрана: выдать вопрос, подумать, ответить или пропустить.
			seq := 0
			for pos := 1; pos <= questions; pos++ {
				var q struct {
					Options []struct {
						Key string `json:"key"`
					} `json:"options"`
				}
				st, took, data, err := u.pc.call(http.MethodPost, questionURL(a.ID, pos, "issue"), nil)
				if err != nil || st != http.StatusOK {
					fail("выдача %d: %d %v %s", pos, st, err, data)
					return
				}
				record(&actions, took)
				_ = json.Unmarshal(data, &q)
				time.Sleep(think)
				seq++
				var path string
				var body any
				method := http.MethodPut
				if pos%4 == 0 {
					method, path, body = http.MethodPost, questionURL(a.ID, pos, "skip"), map[string]any{"seq": seq}
				} else {
					path, body = questionURL(a.ID, pos, "answer"), map[string]any{"keys": []string{q.Options[0].Key}, "seq": seq}
				}
				if st, took, data, err = u.pc.call(method, path, body); err != nil || st != http.StatusOK {
					fail("ответ %d: %d %v %s", pos, st, err, data)
					return
				}
				record(&actions, took)
				time.Sleep(think)
			}
			if st, _, data, err := u.pc.call(http.MethodPost, attemptURL(a.ID, "/finish"), nil); err != nil || st != http.StatusOK {
				fail("завершение: %d %v %s", st, err, data)
			}
		})
	}
	close(begin)
	wg.Wait()
	if len(fails) > 0 {
		t.Fatalf("%d сбоев, первые: %v", len(fails), fails[:min(3, len(fails))])
	}

	sp95, ap95 := percentile(starts, 0.95), percentile(actions, 0.95)
	t.Logf("банк темы: %d вопросов, тестируемых: %d, выдано по %d вопросов", bank, users, questions)
	t.Logf("старт: n=%d p50=%v p95=%v max=%v (норма p95 < 500 мс, NFR-P-3)", len(starts), percentile(starts, 0.5), sp95, percentile(starts, 1))
	t.Logf("выдача, ответ, пропуск: n=%d p50=%v p95=%v max=%v (норма p95 < 200 мс, NFR-P-2)", len(actions), percentile(actions, 0.5), ap95, percentile(actions, 1))
	if sp95 >= 500*time.Millisecond {
		t.Errorf("NFR-P-3: старт p95 = %v, норма < 500 мс", sp95)
	}
	if ap95 >= 200*time.Millisecond {
		t.Errorf("NFR-P-2: действия прохождения p95 = %v, норма < 200 мс", ap95)
	}
}
