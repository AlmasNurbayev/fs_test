//go:build integration

// Интеграционные тесты API на PostgreSQL 19 (scripts/test-integration.sh, task test-integration).
// Каждый запрос и ответ сверяется с api/openapi.yaml через kin-openapi (NFR-M-1).
package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/pdf"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

type env struct {
	t     *testing.T
	srv   *httptest.Server
	pool  *pgxpool.Pool
	users *service.Users
	// attempts — чтобы вызвать фоновое завершение попыток, не дожидаясь таймера.
	attempts *service.Attempts
	// importDir — каталог файлов импорта: после загрузки он должен быть пуст.
	importDir string
	router    routers.Router
}

// newEnv — окружение для большинства тестов: предел частоты запросов к попытке (FR-AC-10)
// поднят, иначе тесты на обход интерфейса, шлющие запросы подряд, упирались бы в него.
// Сам предел проверяют TestAttemptRateLimitHTTP и TestAttemptLatency на значениях по умолчанию.
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvRate(t, 100_000)
}

// newEnvRate — то же с заданным пределом запросов в секунду к попытке; 0 — по умолчанию.
func newEnvRate(t *testing.T, rate int) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL не задан: запуск через task test-integration")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	settings := service.NewSettings(pool, time.Now)
	authSvc := service.NewAuth(pool, settings, time.Now)
	users := service.NewUsers(authSvc)

	images := service.NewImages(authSvc, repo.PGBlobs{})
	docs := service.NewDocuments(authSvc, repo.PGBlobs{}, testRenderer(t))
	e := &env{t: t, pool: pool, users: users, attempts: service.NewAttempts(authSvc, repo.PGBlobs{}), importDir: t.TempDir()}
	// Адрес сервера нужен роутеру для проверки Origin, поэтому обработчик ставится после запуска.
	e.srv = httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(e.srv.Close)
	pub, _ := url.Parse(e.srv.URL)
	e.srv.Config.Handler = NewRouter(Deps{
		Logger: discardLogger(), DB: pool, Version: "test",
		Auth: authSvc, Users: users, Clients: service.NewClients(authSvc), Reports: service.NewReports(authSvc, docs), Examinees: service.NewExaminees(authSvc),
		Projects: service.NewProjects(authSvc), Software: service.NewSoftware(authSvc), Topics: service.NewTopics(authSvc), Questions: service.NewQuestions(authSvc), Images: images, Imports: service.NewImports(authSvc, images, e.importDir, discardLogger()), Tests: service.NewTests(authSvc),
		Assignments: service.NewAssignments(authSvc, pub), Attempts: e.attempts, PublicURL: pub, CookieSecure: false,
		AttemptRate: rate, Organizer: service.NewOrganizer(authSvc, repo.PGBlobs{}, docs),
	})

	doc := loadSpec(t)
	doc.Servers = openapi3.Servers{{URL: e.srv.URL + "/api/v1"}}
	if e.router, err = gorillamux.NewRouter(doc); err != nil {
		t.Fatal(err)
	}
	return e
}

var (
	rendererOnce sync.Once
	renderer     *pdf.Renderer
	rendererErr  error
)

// testRenderer — один Typst на все тесты пакета: шрифты раскладываются один раз (решение 62).
func testRenderer(t *testing.T) *pdf.Renderer {
	t.Helper()
	rendererOnce.Do(func() {
		dir, err := os.MkdirTemp("", "fs_test_pdf")
		if err != nil {
			rendererErr = err
			return
		}
		renderer, rendererErr = pdf.New(context.Background(), dir, pdf.DefaultParallel, pdf.DefaultTimeout)
	})
	if rendererErr != nil {
		t.Fatalf("Typst нужен для интеграционных тестов (README): %v", rendererErr)
	}
	return renderer
}

// unique — уникальный суффикс: тесты не чистят базу и не мешают друг другу.
func unique() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// admin создаёт администратора напрямую через сервис, сразу без обязательной смены пароля.
func (e *env) admin() (login, password string) {
	login = "adm" + unique()
	password = "admin-password-1"
	if _, _, err := e.users.CreateAdmin(context.Background(), login, "Администратор "+login, &password, false); err != nil {
		e.t.Fatal(err)
	}
	return login, password
}

// client — браузер со своими cookie.
type client struct {
	e    *env
	http *http.Client
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

type resp struct {
	status int
	header http.Header
	body   map[string]any
	raw    []byte
}

func (r resp) code() string { s, _ := r.body["code"].(string); return s }

// do отправляет JSON-запрос, сверяя запрос и ответ со спецификацией.
func (c *client) do(method, path string, body any, hdr ...string) resp {
	c.e.t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
		hdr = append([]string{"Content-Type", "application/json"}, hdr...)
	}
	return c.send(method, path, raw, hdr...)
}

// send — то же для тела любого вида.
func (c *client) send(method, path string, raw []byte, hdr ...string) resp {
	t := c.e.t
	t.Helper()
	req, _ := http.NewRequest(method, c.e.srv.URL+"/api/v1"+path, bytes.NewReader(raw))
	if method != http.MethodGet {
		req.Header.Set("X-Requested-With", "fetch")
		req.Header.Set("Origin", c.e.srv.URL)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i+1] == "" {
			req.Header.Del(hdr[i])
		} else {
			req.Header.Set(hdr[i], hdr[i+1])
		}
	}
	for _, ck := range c.http.Jar.Cookies(req.URL) {
		req.AddCookie(ck) // чтобы валидатор видел cookie так же, как сервер
	}

	route, params, err := c.e.router.FindRoute(req)
	if err != nil {
		t.Fatalf("%s %s: нет в спецификации: %v", method, path, err)
	}
	in := &openapi3filter.RequestValidationInput{
		Request: req, PathParams: params, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
	}
	// Намеренно неверные запросы (проверка ошибок) спецификации не обязаны соответствовать.
	checkReq := req.Header.Get("X-Requested-With") != "" || method == http.MethodGet
	if checkReq {
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
			t.Fatalf("%s %s: запрос не по спецификации: %v", method, path, err)
		}
	}
	req.Body = io.NopCloser(bytes.NewReader(raw))
	req.Header.Del("Cookie") // cookie добавит jar

	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)

	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in, Status: res.StatusCode, Header: res.Header,
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	}
	out.SetBodyBytes(data)
	if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
		t.Fatalf("%s %s: ответ %d не по спецификации: %v\n%s", method, path, res.StatusCode, err, data)
	}

	r := resp{status: res.StatusCode, header: res.Header, raw: data}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") && len(data) > 0 {
		_ = json.Unmarshal(data, &r.body)
	}
	return r
}

func (c *client) login(login, password string) resp {
	c.e.t.Helper()
	return c.do(http.MethodPost, "/auth/login", map[string]string{"login": login, "password": password})
}

// changePassword — обязательная смена пароля после входа (FR-AU-8).
func (c *client) changePassword(current, next string) {
	c.e.t.Helper()
	expect(c.e.t, c.do(http.MethodPut, "/me/password", map[string]string{"current_password": current, "new_password": next}),
		http.StatusNoContent, "")
}

func expect(t *testing.T, r resp, status int, code string) {
	t.Helper()
	if r.status != status || (code != "" && r.code() != code) {
		t.Fatalf("ответ %d %q, ожидалось %d %q: %v", r.status, r.code(), status, code, r.body)
	}
}

func TestLoginAndMe(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	c := e.client()

	expect(t, c.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "unauthenticated")
	expect(t, c.login(login, "wrong-password"), http.StatusUnauthorized, "invalid_credentials")
	expect(t, c.login("нет-такого-"+unique(), password), http.StatusUnauthorized, "invalid_credentials")

	r := c.login(strings.ToUpper(login), password) // логин без учёта регистра
	expect(t, r, http.StatusOK, "")
	if r.body["login"] != login {
		t.Fatalf("login = %v", r.body["login"])
	}
	me := c.do(http.MethodGet, "/me", nil)
	expect(t, me, http.StatusOK, "")
	perms, _ := me.body["permissions"].([]any)
	if !containsAny(perms, "users.manage") || me.body["preferred_lang"] != "ru" {
		t.Fatalf("me = %v", me.body)
	}

	expect(t, c.do(http.MethodPut, "/me/preferences", map[string]string{"lang": "kk"}), http.StatusNoContent, "")
	me = c.do(http.MethodGet, "/me", nil)
	if me.body["preferred_lang"] != "kk" {
		t.Fatalf("язык не сохранён: %v", me.body)
	}

	expect(t, c.do(http.MethodGet, "/openapi.yaml", nil), http.StatusOK, "")

	expect(t, c.do(http.MethodPost, "/auth/logout", nil), http.StatusNoContent, "")
	expect(t, c.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestLoginThrottle(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	c := e.client()
	for i := 1; i <= 5; i++ {
		expect(t, c.login(login, "wrong-password"), http.StatusUnauthorized, "invalid_credentials")
	}
	// Шестая попытка — даже с верным паролем — закрыта на минуту (FR-AU-4).
	r := c.login(login, password)
	expect(t, r, http.StatusTooManyRequests, "login_locked")
	if ra := r.header.Get("Retry-After"); ra == "" || ra == "0" {
		t.Fatalf("Retry-After = %q", ra)
	}
	// Блокировка — по паре «логин + IP», а не на всю учётную запись: пользователь входит
	// с другого адреса. Здесь адрес один, поэтому проверяем, что другой логин не задет.
	other, otherPass := e.admin()
	expect(t, c.login(other, otherPass), http.StatusOK, "")
}

func TestCSRFOnAPI(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	c := e.client()
	expect(t, c.login(login, password), http.StatusOK, "")
	expect(t, c.do(http.MethodPost, "/auth/logout", nil, "X-Requested-With", ""), http.StatusForbidden, "csrf_failed")
	expect(t, c.do(http.MethodPost, "/auth/logout", nil, "Origin", "https://evil.example"), http.StatusForbidden, "csrf_failed")
	expect(t, c.do(http.MethodGet, "/me", nil), http.StatusOK, "") // сессия жива
}

func TestSessions(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	a, b := e.client(), e.client()
	expect(t, a.login(login, password), http.StatusOK, "")
	expect(t, b.login(login, password), http.StatusOK, "")

	list := a.do(http.MethodGet, "/auth/sessions", nil)
	expect(t, list, http.StatusOK, "")
	items, _ := list.body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("сессий %d", len(items))
	}
	first := items[0].(map[string]any)
	if first["current"] != true || first["method"] != "password" {
		t.Fatalf("первой должна быть текущая: %v", first)
	}
	cur := int64(first["id"].(float64))
	other := int64(items[1].(map[string]any)["id"].(float64))

	expect(t, a.do(http.MethodDelete, "/auth/sessions/"+itoa(cur), nil), http.StatusConflict, "session_is_current")
	expect(t, a.do(http.MethodDelete, "/auth/sessions/"+itoa(other), nil), http.StatusNoContent, "")
	expect(t, a.do(http.MethodDelete, "/auth/sessions/"+itoa(other), nil), http.StatusNoContent, "") // повтор
	expect(t, b.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "")                         // отзыв сразу
	expect(t, a.do(http.MethodDelete, "/auth/sessions/999999999", nil), http.StatusNotFound, "not_found")

	c := e.client()
	expect(t, c.login(login, password), http.StatusOK, "")
	r := a.do(http.MethodPost, "/auth/sessions/revoke-others", nil)
	expect(t, r, http.StatusOK, "")
	if r.body["revoked"] != float64(1) {
		t.Fatalf("revoked = %v", r.body["revoked"])
	}
	expect(t, c.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "")
	expect(t, a.do(http.MethodGet, "/me", nil), http.StatusOK, "")
}

func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	a, b := e.client(), e.client()
	expect(t, a.login(login, password), http.StatusOK, "")
	expect(t, b.login(login, password), http.StatusOK, "")

	expect(t, a.do(http.MethodPut, "/me/password", map[string]string{"current_password": "wrong-one-1", "new_password": "new-password-1"}),
		http.StatusUnprocessableEntity, "wrong_password")
	expect(t, a.do(http.MethodPut, "/me/password", map[string]string{"current_password": password, "new_password": "short"}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(http.MethodPut, "/me/password", map[string]string{"current_password": password, "new_password": "new-password-1"}),
		http.StatusNoContent, "")

	expect(t, a.do(http.MethodGet, "/me", nil), http.StatusOK, "")            // текущая осталась
	expect(t, b.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "")  // остальные отозваны
	expect(t, e.client().login(login, password), http.StatusUnauthorized, "") // старый пароль не подходит
	expect(t, e.client().login(login, "new-password-1"), http.StatusOK, "")
}

func TestUsersAdmin(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	me := adm.do(http.MethodGet, "/me", nil)
	adminID := int64(me.body["id"].(float64))

	// Создание с генерацией пароля.
	authorLogin := "author" + unique()
	r := adm.do(http.MethodPost, "/users", map[string]any{
		"login": authorLogin, "full_name": "Методист", "email": "m@example.kz", "roles": []string{"author"},
	})
	expect(t, r, http.StatusCreated, "")
	gen, _ := r.body["generated_password"].(string)
	if len(gen) != 10 {
		t.Fatalf("сгенерированный пароль: %q", gen)
	}
	authorID := int64(r.body["user"].(map[string]any)["id"].(float64))

	// Дубль логина без учёта регистра.
	expect(t, adm.do(http.MethodPost, "/users", map[string]any{
		"login": strings.ToUpper(authorLogin), "full_name": "Дубль", "roles": []string{"author"},
	}), http.StatusConflict, "already_exists")
	// Клиенты — только у менеджера; роли — только сотрудников.
	expect(t, adm.do(http.MethodPost, "/users", map[string]any{
		"login": "x" + unique(), "full_name": "Х", "roles": []string{"author"}, "client_ids": []int{1},
	}), http.StatusUnprocessableEntity, "validation_failed")
	// Несуществующий клиент у менеджера.
	expect(t, adm.do(http.MethodPost, "/users", map[string]any{
		"login": "mgr" + unique(), "full_name": "Менеджер", "roles": []string{"manager"}, "client_ids": []int{999999},
	}), http.StatusUnprocessableEntity, "unknown_client")

	// Методист входит: сначала обязан сменить пароль (FR-AU-8), затем к пользователям доступа нет.
	author := e.client()
	r = author.login(authorLogin, gen)
	expect(t, r, http.StatusOK, "")
	if r.body["must_change_password"] != true {
		t.Fatalf("после создания администратором нужна смена пароля: %v", r.body)
	}
	expect(t, author.do(http.MethodGet, "/users", nil), http.StatusForbidden, "password_change_required")
	author.changePassword(gen, "author-own-pass")
	expect(t, author.do(http.MethodGet, "/users", nil), http.StatusForbidden, "forbidden")
	expect(t, author.do(http.MethodGet, "/openapi.yaml", nil), http.StatusForbidden, "forbidden")
	expect(t, author.do(http.MethodGet, "/users/"+itoa(adminID)+"/sessions", nil), http.StatusForbidden, "forbidden")

	// Список и поиск.
	list := adm.do(http.MethodGet, "/users?q="+authorLogin+"&role=author&is_active=true", nil)
	expect(t, list, http.StatusOK, "")
	if list.body["total"] != float64(1) {
		t.Fatalf("поиск: %v", list.body)
	}
	expect(t, adm.do(http.MethodGet, "/users/"+itoa(authorID), nil), http.StatusOK, "")
	expect(t, adm.do(http.MethodGet, "/users/999999999", nil), http.StatusNotFound, "not_found")

	// Сессии методиста видит администратор.
	s := adm.do(http.MethodGet, "/users/"+itoa(authorID)+"/sessions", nil)
	expect(t, s, http.StatusOK, "")
	if n := len(s.body["items"].([]any)); n != 1 {
		t.Fatalf("сессий методиста %d", n)
	}

	// Блокировка отзывает все сессии.
	upd := adm.do(http.MethodPut, "/users/"+itoa(authorID), map[string]any{
		"full_name": "Методист Блокированный", "email": nil, "roles": []string{"author", "manager"}, "is_active": false,
	})
	expect(t, upd, http.StatusOK, "")
	if upd.body["is_active"] != false || upd.body["email"] != nil {
		t.Fatalf("update: %v", upd.body)
	}
	expect(t, author.do(http.MethodGet, "/me", nil), http.StatusUnauthorized, "")
	expect(t, e.client().login(authorLogin, "author-own-pass"), http.StatusUnauthorized, "invalid_credentials")

	// Разблокировка и сброс пароля.
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(authorID), map[string]any{
		"full_name": "Методист", "roles": []string{"author"}, "is_active": true,
	}), http.StatusOK, "")
	rp := adm.do(http.MethodPut, "/users/"+itoa(authorID)+"/password", map[string]any{})
	expect(t, rp, http.StatusOK, "")
	newPass, _ := rp.body["generated_password"].(string)
	expect(t, e.client().login(authorLogin, newPass), http.StatusOK, "")
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(authorID)+"/password", map[string]any{"password": "short"}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Отзыв всех сессий методиста.
	r = adm.do(http.MethodDelete, "/users/"+itoa(authorID)+"/sessions", nil)
	expect(t, r, http.StatusOK, "")

	// Себя администратор не разжалует и не блокирует.
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(adminID), map[string]any{
		"full_name": "Я", "roles": []string{"author"}, "is_active": true,
	}), http.StatusConflict, "cannot_modify_self")
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(adminID), map[string]any{
		"full_name": "Я", "roles": []string{"admin"}, "is_active": true,
	}), http.StatusOK, "")

	// Неизвестные поля и неверный JSON — 400.
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(authorID), map[string]any{
		"full_name": "Х", "roles": []string{"author"}, "is_active": true, "password_hash": "x",
	}, "X-Requested-With", "fetch"), http.StatusBadRequest, "bad_request")
}

// Менеджер управляет сессиями только тестируемых своих клиентов; сотрудник организатора
// для него выглядит как несуществующий (NFR-S-2).
func TestManagerSessionsScope(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")
	mgrLogin := "mgr" + unique()
	r := adm.do(http.MethodPost, "/users", map[string]any{
		"login": mgrLogin, "full_name": "Менеджер", "roles": []string{"manager"}, "password": "manager-pass-1",
	})
	expect(t, r, http.StatusCreated, "")
	me := adm.do(http.MethodGet, "/me", nil)
	adminID := int64(me.body["id"].(float64))

	mgr := e.client()
	expect(t, mgr.login(mgrLogin, "manager-pass-1"), http.StatusOK, "")
	mgr.changePassword("manager-pass-1", "manager-own-pass")
	expect(t, mgr.do(http.MethodGet, "/users/"+itoa(adminID)+"/sessions", nil), http.StatusNotFound, "not_found")
	expect(t, mgr.do(http.MethodDelete, "/users/"+itoa(adminID)+"/sessions", nil), http.StatusNotFound, "not_found")
}

// Обязательная смена пароля (FR-AU-8): что доступно до неё и когда она снова требуется.
func TestMustChangePassword(t *testing.T) {
	e := newEnv(t)
	login, password := e.admin()
	adm := e.client()
	expect(t, adm.login(login, password), http.StatusOK, "")

	userLogin := "staff" + unique()
	r := adm.do(http.MethodPost, "/users", map[string]any{
		"login": userLogin, "full_name": "Сотрудник", "roles": []string{"manager"}, "password": "given-by-admin",
	})
	expect(t, r, http.StatusCreated, "")
	user := r.body["user"].(map[string]any)
	if user["must_change_password"] != true {
		t.Fatalf("созданный администратором: %v", user)
	}
	id := int64(user["id"].(float64))

	c := e.client()
	expect(t, c.login(userLogin, "given-by-admin"), http.StatusOK, "")
	me := c.do(http.MethodGet, "/me", nil)
	expect(t, me, http.StatusOK, "")
	if me.body["must_change_password"] != true {
		t.Fatalf("/me: %v", me.body)
	}
	// До смены — только профиль, смена пароля и выход.
	expect(t, c.do(http.MethodGet, "/auth/sessions", nil), http.StatusForbidden, "password_change_required")
	expect(t, c.do(http.MethodPut, "/me/preferences", map[string]string{"lang": "kk"}), http.StatusForbidden, "password_change_required")
	// Тот же пароль — тоже смена: требование снимается, проверяется только длина.
	c.changePassword("given-by-admin", "my-own-password")
	me = c.do(http.MethodGet, "/me", nil)
	if me.body["must_change_password"] != false {
		t.Fatalf("после смены: %v", me.body)
	}
	expect(t, c.do(http.MethodGet, "/auth/sessions", nil), http.StatusOK, "")

	// Сброс администратором — снова обязательная смена; свой сброс — нет.
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(id)+"/password", map[string]any{"password": "reset-by-admin"}), http.StatusOK, "")
	u := adm.do(http.MethodGet, "/users/"+itoa(id), nil)
	if u.body["must_change_password"] != true {
		t.Fatalf("после сброса: %v", u.body)
	}
	c2 := e.client()
	expect(t, c2.login(userLogin, "reset-by-admin"), http.StatusOK, "")
	expect(t, c2.do(http.MethodGet, "/auth/sessions", nil), http.StatusForbidden, "password_change_required")
	expect(t, c2.do(http.MethodPost, "/auth/logout", nil), http.StatusNoContent, "")

	adminID := int64(adm.do(http.MethodGet, "/me", nil).body["id"].(float64))
	expect(t, adm.do(http.MethodPut, "/users/"+itoa(adminID)+"/password", map[string]any{"password": "admin-password-2"}), http.StatusOK, "")
	if me := adm.do(http.MethodGet, "/me", nil); me.body["must_change_password"] != false {
		t.Fatalf("свой пароль администратор менять не обязан: %v", me.body)
	}
}

// Первый администратор из окружения не создаётся, если активный администратор уже есть.
func TestBootstrapAdminSkipsWhenAdminExists(t *testing.T) {
	e := newEnv(t)
	e.admin()
	login := "boot" + unique()
	_, err := e.users.BootstrapAdmin(context.Background(), login, "Первый", "bootstrap-pass-1")
	if !errors.Is(err, service.ErrAdminExists) {
		t.Fatalf("ожидалась ErrAdminExists, получено %v", err)
	}
	expect(t, e.client().login(login, "bootstrap-pass-1"), http.StatusUnauthorized, "invalid_credentials")
}

func containsAny(list []any, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
