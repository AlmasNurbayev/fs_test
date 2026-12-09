//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// useQuestion включает вопрос в настоящую попытку: тестирование из одного вопроса, назначение
// и старт. Отметки «использован» в таблице вопросов нет — это факт попыток (FR-Q-7, решение 101).
func (e *env) useQuestion(t *testing.T, adm *client, question int64) (attempt int64) {
	t.Helper()
	_, attempt = e.startWith(t, adm, question)
	return attempt
}

// startWith готовит всё для старта попытки с вопросом и стартует её. Возвращает ID назначения.
func (e *env) startWith(t *testing.T, adm *client, question int64) (assignment, attempt int64) {
	t.Helper()
	assignment, userID := e.assignQuestion(t, adm, question)
	view, _, err := e.attempts.Start(context.Background(), &auth.Principal{UserID: userID}, service.ClientMeta{}, assignment, e.questionLang(t, question))
	if err != nil {
		t.Fatal(err)
	}
	return assignment, view.ID
}

// questionLang — язык, на котором у вопроса есть текст: русский, а если его нет — казахский.
func (e *env) questionLang(t *testing.T, question int64) string {
	t.Helper()
	var ru bool
	if err := e.pool.QueryRow(context.Background(), `SELECT text IS NOT NULL FROM questions WHERE id = $1`, question).Scan(&ru); err != nil {
		t.Fatal(err)
	}
	if ru {
		return "ru"
	}
	return "kk"
}

// assignQuestion создаёт тестирование из одного вопроса и назначает его новому сотруднику;
// возвращает ID назначения и учётной записи сотрудника.
func (e *env) assignQuestion(t *testing.T, adm *client, question int64) (assignment, userID int64) {
	t.Helper()
	ctx := context.Background()
	var topic int64
	var owner *int64
	if err := e.pool.QueryRow(ctx, `SELECT topic_id, owner_client_id FROM questions WHERE id = $1`, question).Scan(&topic, &owner); err != nil {
		t.Fatal(err)
	}
	tag := unique()
	var clientID int64
	if owner != nil {
		clientID = *owner
	} else {
		clientID = newClient(t, adm, "use"+tag, "Использование "+tag)
	}
	project := int64Of(t, adm.do(http.MethodPost, "/projects", map[string]any{"client_id": clientID, "name": "Проект " + tag}))
	gen := adm.do(http.MethodPost, "/clients/"+itoa(clientID)+"/examinees/generate", map[string]any{
		"people": []map[string]any{{"full_name": "Сотрудник " + tag}},
	})
	expect(t, gen, http.StatusCreated, "")
	examinee := int64(gen.body["items"].([]any)[0].(map[string]any)["examinee"].(map[string]any)["id"].(float64))
	if err := e.pool.QueryRow(ctx, `SELECT user_id FROM examinees WHERE id = $1`, examinee).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	test := int64Of(t, adm.do(http.MethodPost, "/tests", maps.Clone(map[string]any{
		"project_id": project, "name": "Из одного вопроса " + tag, "name_kk": nil, "lang_ru": e.questionLang(t, question) == "ru", "lang_kk": e.questionLang(t, question) == "kk",
		"description": nil, "software_version_id": nil, "time_limit_sec": 1800, "pass_mode": "percent", "pass_score": 70,
		"max_attempts": 1, "shuffle_questions": true, "shuffle_options": true, "result_visibility": "summary",
		"issue_certificate": false, "rules": []any{}, "question_source": "list", "question_ids": []int64{question}, "list_count": 1,
	})))
	expect(t, adm.do(http.MethodPost, "/tests/"+itoa(test)+"/publish", nil), http.StatusOK, "")
	loc := time.FixedZone("Almaty", 5*3600)
	r := adm.do(http.MethodPost, "/assignments", map[string]any{
		"test_id": test, "examinee_ids": []int64{examinee}, "time_zone": "Asia/Almaty", "access_method": "password",
		"ends_at": time.Now().In(loc).AddDate(0, 0, 2).Format("2006-01-02T15:04"),
	})
	expect(t, r, http.StatusCreated, "")
	return int64(r.body["created"].([]any)[0].(map[string]any)["id"].(float64)), userID
}

// pendingStart изображает старт попытки с вопросом q, который ещё не зафиксирован: как
// service.Attempts.Start, транзакция держит FOR SHARE на строке вопроса и уже вставила строку
// attempt_questions (по образцу строки настоящей попытки host). Возвращает транзакцию и PID её
// соединения, чтобы дождаться, когда другой запрос встанет за её блокировкой.
func (e *env) pendingStart(t *testing.T, q, host int64) (pgx.Tx, int) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	var pid int
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM questions WHERE id = $1 FOR SHARE`, q); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(ctx, `INSERT INTO attempt_questions (attempt_id, position, question_id, option_order, option_keys)
		SELECT attempt_id, position + 1, $1, option_order, option_keys FROM attempt_questions
		WHERE attempt_id = $2 ORDER BY position DESC LIMIT 1`, q, host)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("строка попытки: %v, %d", err, tag.RowsAffected())
	}
	return tx, pid
}

// waitBlockedBy ждёт, пока какое-нибудь соединение встанет в очередь за блокировкой соединения pid.
func (e *env) waitBlockedBy(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		var n int
		if err := e.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, pid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
	}
	t.Fatal("запрос так и не встал за блокировкой старта")
}

// asyncResult — ответ запроса, отправленного из отдельной горутины.
type asyncResult struct {
	status int
	body   map[string]any
	err    error
}

// callAsync отправляет запрос в отдельной горутине: t.Fatal там вызывать нельзя, поэтому ответ
// возвращается в канал.
func (e *env) callAsync(adm *client, method, path string, body any) <-chan asyncResult {
	out := make(chan asyncResult, 1)
	go func() {
		c := &perfClient{http: adm.http, base: e.srv.URL}
		status, _, data, err := c.call(method, path, body)
		var parsed map[string]any
		if err == nil && len(data) > 0 {
			err = json.Unmarshal(data, &parsed)
		}
		out <- asyncResult{status, parsed, err}
	}()
	return out
}

// FR-Q-7: удаление вопроса, пока не зафиксирован старт попытки с ним. Удаление ждёт старт и
// отвечает question_used — не 500 от внешнего ключа attempt_questions и не частичным удалением,
// после которого у использованного вопроса пропали отключения для клиентов и ссылки копий.
func TestQuestionDeleteVersusStart(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	ctx := context.Background()
	topic := int64Of(t, adm.do(http.MethodPost, "/topics", map[string]any{"name": "Удаление и старт " + unique()}))
	newQuestion := func(text string) int64 {
		return int64Of(t, adm.do(http.MethodPost, "/questions", map[string]any{
			"topic_id": topic, "type": "single", "text": text + " " + unique(),
			"options": []any{map[string]any{"text": "Да", "is_correct": true}, map[string]any{"text": "Нет", "is_correct": false}},
		}))
	}
	host := e.useQuestion(t, adm, newQuestion("Образец"))
	exists := func(q int64) bool {
		var ok bool
		if err := e.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE id = $1)`, q).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// Одиночное удаление.
	single := newQuestion("Одиночное")
	tx, pid := e.pendingStart(t, single, host)
	done := e.callAsync(adm, http.MethodDelete, "/questions/"+itoa(single), nil)
	e.waitBlockedBy(t, pid)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.err != nil || r.status != http.StatusConflict || r.body["code"] != "question_used" {
		t.Fatalf("одиночное удаление: %d %v %v", r.status, r.body, r.err)
	}
	if !exists(single) {
		t.Fatal("одиночное удаление: использованный вопрос удалён")
	}

	// Массовое удаление: целиком или никак.
	used, free := newQuestion("Массовое, попадёт в попытку"), newQuestion("Массовое, свободное")
	copyID := int64Of(t, adm.do(http.MethodPost, "/questions/"+itoa(used)+"/clone", nil))
	if _, err := e.pool.Exec(ctx, `INSERT INTO client_question_exclusions (client_id, question_id, excluded_by)
		SELECT (SELECT max(id) FROM clients), $1, (SELECT min(id) FROM users)`, used); err != nil {
		t.Fatal(err)
	}
	tx, pid = e.pendingStart(t, used, host)
	done = e.callAsync(adm, http.MethodPost, "/questions/bulk", map[string]any{"action": "delete", "ids": []int64{used, free}})
	e.waitBlockedBy(t, pid)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || r.status != http.StatusConflict || r.body["code"] != "bulk_rejected" {
		t.Fatalf("массовое удаление: %d %v %v", r.status, r.body, r.err)
	}
	items := r.body["details"].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != float64(used) || items[0].(map[string]any)["code"] != "question_used" {
		t.Fatalf("массовое удаление, причины: %v", items)
	}
	if !exists(used) || !exists(free) {
		t.Fatal("массовое удаление: удалена часть вопросов")
	}
	var source *int64
	var excluded int
	if err := e.pool.QueryRow(ctx, `SELECT source_question_id, (SELECT count(*) FROM client_question_exclusions WHERE question_id = $2)
		FROM questions WHERE id = $1`, copyID, used).Scan(&source, &excluded); err != nil {
		t.Fatal(err)
	}
	if source == nil || *source != used || excluded != 1 {
		t.Fatalf("массовое удаление тронуло использованный вопрос: ссылка копии %v, отключений %d", source, excluded)
	}
}

func int64Of(t *testing.T, r resp) int64 {
	t.Helper()
	expect(t, r, http.StatusCreated, "")
	return int64(r.body["id"].(float64))
}

// FR-Q-7: правка вопроса и старт попытки с ним идут одновременно. Какой бы из них ни успел
// первым, в попытке не остаётся вариантов, которых уже нет у вопроса, а после старта правка
// текста отклоняется.
func TestQuestionEditVersusStart(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	topic := int64Of(t, adm.do(http.MethodPost, "/topics", map[string]any{"name": "Гонка " + unique()}))
	edited, rejected := 0, 0
	for round := 0; round < 25; round++ {
		tag := unique()
		q := int64Of(t, adm.do(http.MethodPost, "/questions", map[string]any{
			"topic_id": topic, "type": "single", "text": "Вопрос " + tag,
			"options": []any{map[string]any{"text": "Да", "is_correct": true}, map[string]any{"text": "Нет", "is_correct": false}},
		}))
		assignment, userID := e.assignQuestion(t, adm, q)

		var (
			wg     sync.WaitGroup
			begin  = make(chan struct{})
			status int
			startE error
		)
		wg.Go(func() {
			<-begin
			_, _, startE = e.attempts.Start(context.Background(), &auth.Principal{UserID: userID}, service.ClientMeta{}, assignment, "ru")
		})
		wg.Go(func() {
			<-begin
			time.Sleep(time.Duration(round%5) * 6 * time.Millisecond) // сдвиг: правка то раньше старта, то позже
			c := &perfClient{http: adm.http, base: e.srv.URL}
			status, _, _, _ = c.call(http.MethodPut, "/questions/"+itoa(q), map[string]any{
				"topic_id": topic, "type": "single", "text": "Правка " + tag, "weight": 1, "difficulty": nil, "explanation": nil,
				"software_id": nil, "version_from_id": nil, "version_to_id": nil, "is_active": true, "text_kk": nil, "explanation_kk": nil,
				"image_ids": []int64{},
				"options":   []any{map[string]any{"text": "Верно", "is_correct": true}, map[string]any{"text": "Неверно", "is_correct": false}, map[string]any{"text": "Не знаю", "is_correct": false}},
			})
		})
		close(begin)
		wg.Wait()
		if startE != nil {
			t.Fatalf("старт: %v", startE)
		}
		switch status {
		case http.StatusOK:
			edited++
		case http.StatusConflict:
			rejected++
		default:
			t.Fatalf("правка: %d", status)
		}
		// Инвариант: все варианты попытки есть у вопроса; совпадают с тем, что у вопроса сейчас.
		var dangling int
		if err := e.pool.QueryRow(context.Background(), `
			SELECT count(*) FROM attempt_questions aq, unnest(aq.option_order) o(id)
			WHERE aq.question_id = $1 AND NOT EXISTS (SELECT 1 FROM answer_options x WHERE x.id = o.id AND x.question_id = $1)`, q).Scan(&dangling); err != nil {
			t.Fatal(err)
		}
		if dangling != 0 {
			t.Fatalf("раунд %d (правка %d): в попытке %d вариантов, которых у вопроса уже нет", round, status, dangling)
		}
		// После старта текст больше не правится.
		c := &perfClient{http: adm.http, base: e.srv.URL}
		st, _, _, _ := c.call(http.MethodPut, "/questions/"+itoa(q), map[string]any{
			"topic_id": topic, "type": "single", "text": "Ещё правка " + tag, "weight": 1, "difficulty": nil, "explanation": nil,
			"software_id": nil, "version_from_id": nil, "version_to_id": nil, "is_active": true, "text_kk": nil, "explanation_kk": nil,
			"image_ids": []int64{},
			"options":   []any{map[string]any{"text": "А", "is_correct": true}, map[string]any{"text": "Б", "is_correct": false}},
		})
		if st != http.StatusConflict {
			t.Fatalf("правка после старта: %d, ждали 409", st)
		}
	}
	t.Logf("из 25 гонок правка успела раньше старта %d раз, отклонена %d", edited, rejected)
}
