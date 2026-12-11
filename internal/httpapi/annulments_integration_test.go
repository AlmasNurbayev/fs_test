//go:build integration

package httpapi

import (
	"net/http"
	"testing"
	"time"
)

// FR-AN-1, FR-AN-2, FR-AN-5, FR-RE-6: аннулирование результата и его отмена.
func TestAnnulments(t *testing.T) {
	w := newAttemptWorld(t, 3)
	p0, p1, p2 := w.people[0], w.people[1], w.people[2]
	test := w.test("Аннулирование "+w.tag, "summary")
	a0, _ := w.assign(test, "password", p0)
	a1, _ := w.assign(test, "password", p1)
	a2, _ := w.assign(test, "password", p2)
	c0, c1, c2 := w.login(p0), w.login(p1), w.login(p2)
	first := passAttempt(t, c0, a0, true, false)
	second := passAttempt(t, c1, a1, false, false)
	open := passAttempt(t, c2, a2, true, true)
	clientID := int64(w.count(`SELECT client_id FROM projects WHERE id = $1`, w.project))
	mgr := w.e.staff(w.adm, []string{"manager"}, []int64{clientID})
	other := w.e.staff(w.adm, []string{"manager"}, []int64{newClient(t, w.adm, "an"+w.tag, "Другой "+w.tag)})
	// Сертификат пока выдаётся вручную: проверяем, что аннулирование его отзывает (FR-RE-6).
	w.exec(`INSERT INTO certificates (number, attempt_id) VALUES ($1, $2)`, "T-"+w.tag, first)

	annul := func(c *client, reason string, ids ...int64) resp {
		return c.do(http.MethodPost, "/attempts/annul", map[string]any{"attempt_ids": ids, "reason": reason})
	}
	restore := func(c *client, id int64, reason string) resp {
		return c.do(http.MethodPost, "/attempts/"+itoa(id)+"/restore", map[string]any{"reason": reason})
	}

	// Проверки: причина обязательна, идущую нельзя, чужую не видно, тестируемому — 403.
	expect(t, annul(mgr, "  ", first), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, annul(mgr, "Списывал", first, open), http.StatusConflict, "attempt_not_finished")
	expect(t, annul(other, "Списывал", first), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, annul(mgr, "Списывал", first, 1<<40), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, annul(c0, "Списывал", first), http.StatusForbidden, "forbidden")
	expect(t, restore(other, first, "Ошибка"), http.StatusNotFound, "not_found")
	if n := w.count(`SELECT count(*) FROM attempts WHERE id = ANY($1) AND annulled_at IS NOT NULL`, []int64{first, second}); n != 0 {
		t.Fatalf("после отказов аннулировано: %d", n)
	}

	// Пакет с одной причиной; повтор ничего не дублирует.
	expect(t, annul(mgr, "Списывал", first, second), http.StatusNoContent, "")
	expect(t, annul(mgr, "Списывал", first, second), http.StatusNoContent, "")
	if n := w.count(`SELECT count(*) FROM attempt_annulments WHERE attempt_id = ANY($1) AND action = 'annul'`, []int64{first, second}); n != 2 {
		t.Errorf("история аннулирования: %d", n)
	}
	if n := w.count(`SELECT count(*) FROM certificates WHERE attempt_id = $1 AND revoked_at IS NOT NULL`, first); n != 1 {
		t.Error("сертификат не отозван")
	}
	r := mgr.do(http.MethodGet, "/attempts/"+itoa(first), nil)
	expect(t, r, http.StatusOK, "")
	if a, _ := r.body["annulment"].(map[string]any); a == nil || a["reason"] != "Списывал" {
		t.Errorf("аннулирование в детализации: %v", r.body["annulment"])
	}

	// Тестируемый видит «аннулирован» без баллов и причины (FR-AN-5).
	r = c0.do(http.MethodGet, attemptURL(first, "/result"), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["annulled"] != true || r.body["score"] != nil || r.body["passed"] != nil {
		t.Errorf("результат тестируемого: %v", r.body)
	}

	// Отмена с причиной: попытка снова учитывается, сертификат действителен, история — обе записи.
	expect(t, restore(mgr, first, "  "), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, restore(mgr, first, "Ошибка проверки"), http.StatusNoContent, "")
	expect(t, restore(mgr, first, "Ошибка проверки"), http.StatusNoContent, "")
	r = mgr.do(http.MethodGet, "/attempts/"+itoa(first), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["annulment"] != nil {
		t.Errorf("аннулирование не снято: %v", r.body["annulment"])
	}
	history, _ := r.body["annulments"].([]any)
	if len(history) != 2 || history[0].(map[string]any)["action"] != "annul" ||
		history[1].(map[string]any)["action"] != "restore" || history[1].(map[string]any)["reason"] != "Ошибка проверки" {
		t.Errorf("история: %v", history)
	}
	if n := w.count(`SELECT count(*) FROM certificates WHERE attempt_id = $1 AND revoked_at IS NULL`, first); n != 1 {
		t.Error("сертификат не возвращён")
	}
	r = c0.do(http.MethodGet, attemptURL(first, "/result"), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["annulled"] != false || r.body["score"] == nil {
		t.Errorf("результат после отмены: %v", r.body)
	}
}

// Решение 127: назначение черновика публикует его в той же транзакции.
func TestAssignDraft(t *testing.T) {
	w := newAttemptWorld(t, 2)
	p0 := w.people[0]
	draft := w.created(w.adm.do(http.MethodPost, "/tests", map[string]any{
		"project_id": w.project, "name": "Черновик " + w.tag, "name_kk": nil, "lang_ru": true, "lang_kk": false,
		"description": nil, "software_version_id": nil, "time_limit_sec": 1800,
		"pass_mode": "percent", "pass_score": 70, "max_attempts": 1, "shuffle_questions": true,
		"shuffle_options": true, "result_visibility": "summary", "issue_certificate": false,
		"rules": []any{map[string]any{"topic_id": w.topic, "include_subtopics": true, "question_count": 3}},
	}))
	body := func(publish bool, people ...attemptPerson) map[string]any {
		ids := make([]int64, len(people))
		for i, x := range people {
			ids[i] = x.id
		}
		return map[string]any{
			"test_id": draft, "examinee_ids": ids, "time_zone": "Asia/Almaty", "access_method": "password",
			"ends_at": time.Now().AddDate(0, 0, 2).Format("2006-01-02T15:04"), "publish": publish,
		}
	}
	status := func() string {
		r := w.adm.do(http.MethodGet, "/tests/"+itoa(draft), nil)
		expect(t, r, http.StatusOK, "")
		return r.body["status"].(string)
	}

	// Без publish — как раньше.
	expect(t, w.adm.do(http.MethodPost, "/assignments", body(false, p0)), http.StatusConflict, "test_not_published")

	// Все пропущены — тестирование остаётся черновиком.
	w.exec(`UPDATE examinees SET is_active = false WHERE id = $1`, p0.id)
	r := w.adm.do(http.MethodPost, "/assignments", body(true, p0))
	expect(t, r, http.StatusCreated, "")
	if s := status(); s != "draft" {
		t.Errorf("без назначений статус %q", s)
	}
	w.exec(`UPDATE examinees SET is_active = true WHERE id = $1`, p0.id)

	// Вопросов не хватает — ни публикации, ни назначения.
	w.exec(`UPDATE test_rules SET question_count = 50 WHERE test_id = $1`, draft)
	expect(t, w.adm.do(http.MethodPost, "/assignments", body(true, p0)), http.StatusConflict, "test_not_ready")
	if s := status(); s != "draft" {
		t.Errorf("после отказа статус %q", s)
	}
	w.exec(`UPDATE test_rules SET question_count = 3 WHERE test_id = $1`, draft)

	// С publish — назначено и опубликовано.
	expect(t, w.adm.do(http.MethodPost, "/assignments", body(true, p0)), http.StatusCreated, "")
	if s := status(); s != "published" {
		t.Errorf("после назначения статус %q", s)
	}
	if n := w.count(`SELECT count(*) FROM assignments WHERE test_id = $1`, draft); n != 1 {
		t.Errorf("назначений: %d", n)
	}
}
