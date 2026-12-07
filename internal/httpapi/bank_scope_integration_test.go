//go:build integration

// Менеджер ведёт банк вопросов (решение 85), но материал чужих клиентов для него не существует
// ни в одном запросе (FR-ROLE-2, FR-OWN-3, NFR-S-3).
package httpapi

import (
	"maps"
	"net/http"
	"testing"
)

func TestBankScope(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	tag := unique()
	own := newClient(t, adm, "bso"+tag, "Свой банк "+tag)
	foreign := newClient(t, adm, "bsf"+tag, "Чужой банк "+tag)
	mgr := e.staff(adm, []string{"manager"}, []int64{own})

	id := func(r resp) int64 {
		t.Helper()
		expect(t, r, http.StatusCreated, "")
		return int64(r.body["id"].(float64))
	}
	question := func(topic int64, change map[string]any) map[string]any {
		b := map[string]any{
			"topic_id": topic, "type": "single", "text": "Вопрос области " + tag, "is_active": true, "image_ids": []int64{},
			"options": []map[string]any{{"text": "Да", "is_correct": true}, {"text": "Нет", "is_correct": false}},
		}
		maps.Copy(b, change)
		return b
	}

	// Чужой материал заводит администратор.
	fTopic := id(adm.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": foreign, "name": "Чужая " + tag}))
	fImage := id(adm.upload("client:"+itoa(foreign), "чужая.png", pngFile(t)))
	fq := id(adm.do(http.MethodPost, "/questions", question(fTopic, map[string]any{"image_ids": []int64{fImage}})))

	// Библиотеку и своего клиента менеджер ведёт сам, с правильными ответами.
	libTopic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"name": "Библиотека " + tag}))
	ownTopic := id(mgr.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": own, "name": "Своя " + tag}))
	lq := id(mgr.do(http.MethodPost, "/questions", question(libTopic, nil)))
	oq := id(mgr.do(http.MethodPost, "/questions", question(ownTopic, nil)))
	r := mgr.do(http.MethodGet, "/questions/"+itoa(oq), nil)
	expect(t, r, http.StatusOK, "")
	if r.body["options"].([]any)[0].(map[string]any)["is_correct"] != true {
		t.Fatalf("правильный ответ: %v", r.body)
	}
	ownImage := id(mgr.upload("client:"+itoa(own), "своя.png", pngFile(t)))

	// Список: без чужих вопросов — и без фильтра, и с фильтром по чужим теме и клиенту.
	for query, want := range map[string]float64{
		"q=" + tag:                      2, // lq и oq
		"topic_id=" + itoa(fTopic):      0,
		"owner=client:" + itoa(foreign): 0,
		"owner=client:" + itoa(own):     1,
		"topic_id=" + itoa(libTopic):    1,
	} {
		r = mgr.do(http.MethodGet, "/questions?"+query, nil)
		expect(t, r, http.StatusOK, "")
		if r.body["total"] != want {
			t.Fatalf("%s: %v вместо %v", query, r.body["total"], want)
		}
	}

	// Чужие вопрос, тема и картинка «не найдены».
	fPath := "/questions/" + itoa(fq)
	for _, r := range []resp{
		mgr.do(http.MethodGet, fPath, nil),
		mgr.do(http.MethodPut, fPath, question(fTopic, nil)),
		mgr.do(http.MethodPost, fPath+"/clone", nil),
		mgr.do(http.MethodDelete, fPath, nil),
		mgr.do(http.MethodPut, "/topics/"+itoa(fTopic), map[string]any{"parent_id": nil, "name": "Взлом", "is_active": true}),
		mgr.do(http.MethodDelete, "/topics/"+itoa(fTopic), nil),
		mgr.do(http.MethodPost, "/topics", map[string]any{"owner_client_id": foreign, "name": "Взлом"}),
		mgr.do(http.MethodGet, "/images/"+itoa(fImage), nil),
		mgr.upload("client:"+itoa(foreign), "x.png", pngFile(t)),
	} {
		expect(t, r, http.StatusNotFound, "not_found")
	}

	// Чужие тема и картинка в своём запросе — как несуществующие.
	for _, r := range []resp{
		mgr.do(http.MethodPost, "/questions", question(fTopic, nil)),
		mgr.do(http.MethodPut, "/questions/"+itoa(lq), question(fTopic, nil)),
		mgr.do(http.MethodPost, "/questions", question(ownTopic, map[string]any{"image_ids": []int64{fImage}})),
		mgr.do(http.MethodPost, "/topics", map[string]any{"parent_id": fTopic, "name": "Взлом"}),
		mgr.do(http.MethodPut, "/topics/"+itoa(ownTopic), map[string]any{"parent_id": fTopic, "name": "Своя " + tag, "is_active": true}),
		mgr.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "move", "ids": []int64{lq}, "topic_id": fTopic}),
	} {
		expect(t, r, http.StatusUnprocessableEntity, "validation_failed")
	}
	expect(t, mgr.do(http.MethodPut, "/questions/"+itoa(oq), question(ownTopic, map[string]any{"image_ids": []int64{ownImage}})),
		http.StatusOK, "")

	// Массовое действие с чужим вопросом отклоняется целиком.
	r = mgr.do(http.MethodPost, "/questions/bulk", map[string]any{"action": "delete", "ids": []int64{lq, fq}})
	expect(t, r, http.StatusConflict, "bulk_rejected")
	items := r.body["details"].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["code"] != "not_found" {
		t.Fatalf("причины: %v", items)
	}

	// Ничего чужого не изменилось.
	expect(t, adm.do(http.MethodGet, fPath, nil), http.StatusOK, "")
	expect(t, mgr.do(http.MethodGet, "/questions/"+itoa(lq), nil), http.StatusOK, "")
}
