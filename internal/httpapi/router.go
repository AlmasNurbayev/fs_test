package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AlmasNurbayev/fs_test/api"
	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/eventlog"
	"github.com/AlmasNurbayev/fs_test/internal/logging"
	"github.com/AlmasNurbayev/fs_test/internal/service"
)

// Pinger — проверка доступности БД для /healthz.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps — зависимости HTTP-слоя.
type Deps struct {
	Logger  *slog.Logger
	DB      Pinger
	Version string
	// Readiness — замечания к готовности сверх доступности БД (секции журнала, FR-AC-13);
	// ошибка — база недоступна. Не задана — замечаний нет.
	Readiness func(ctx context.Context) ([]eventlog.Problem, error)
	// AttemptRate — запросов в секунду к одной попытке (FR-AC-10); 0 — по умолчанию. Тесты на
	// обход интерфейса шлют сотни запросов подряд и поднимают предел.
	AttemptRate int

	Auth        *service.Auth
	Users       *service.Users
	Clients     *service.Clients
	Examinees   *service.Examinees
	Projects    *service.Projects
	Software    *service.Software
	Topics      *service.Topics
	Questions   *service.Questions
	Images      *service.Images
	Imports     *service.Imports
	Tests       *service.Tests
	Assignments *service.Assignments
	Attempts    *service.Attempts
	Reports     *service.Reports
	Organizer   *service.Organizer

	PublicURL      *url.URL       // для проверки Origin (CSRF)
	CookieSecure   bool           // Secure-cookie и префикс __Host-
	TrustedProxies []netip.Prefix // кому верить в X-Forwarded-For
	Now            func() time.Time
}

// Лимит запросов входа с одного IP (NFR-S-6), сверх задержки по паре «логин + IP».
const (
	loginRateLimit  = 30
	loginRateWindow = time.Minute
	// По ссылке подбирать нечего (токен случайный), а учебная группа за одним адресом
	// открывает ссылки разом.
	linkRateLimit = 300

	// Прохождение: запросов в секунду на одну попытку (FR-AC-10). Человеку хватает с запасом,
	// а цикл на скриптах упирается в предел. Картинки — отдельным счётчиком: у вопроса их до 10.
	attemptRateLimit  = 10
	imageRateLimit    = 30
	attemptRateWindow = time.Second

	// Загрузка файлов на пользователя в минуту (NFR-S-6, решение 132): картинки и логотип —
	// с запасом на пачку картинок в редакторе вопроса, импорт — тяжёлый разбор до 200 МБ.
	uploadRateLimit  = 60
	importRateLimit  = 10
	uploadRateWindow = time.Minute
)

// NewRouter собирает маршруты. Всё API — под префиксом /api/v1, описано в api/openapi.yaml.
func NewRouter(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	attemptRate, imageRate := attemptRateLimit, imageRateLimit
	if d.AttemptRate > 0 {
		attemptRate, imageRate = d.AttemptRate, d.AttemptRate
	}
	cookie := newSessionCookie(d.CookieSecure)
	ah := &authHandlers{
		svc: d.Auth, cookie: cookie,
		limiter: newRateLimiter[netip.Addr](loginRateLimit, loginRateWindow, d.Now),
		links:   newRateLimiter[netip.Addr](linkRateLimit, loginRateWindow, d.Now),
	}
	uh := &userHandlers{users: d.Users, auth: d.Auth}
	ch := &clientHandlers{clients: d.Clients}
	rh := &reportHandlers{svc: d.Reports}
	eh := &examineeHandlers{svc: d.Examinees}
	ph := &projectHandlers{svc: d.Projects}
	sh := &softwareHandlers{svc: d.Software}
	th := &topicHandlers{svc: d.Topics}
	qh := &questionHandlers{svc: d.Questions}
	ih := &imageHandlers{svc: d.Images}
	mh := &importHandlers{svc: d.Imports}
	xh := &testHandlers{svc: d.Tests}
	nh := &assignmentHandlers{svc: d.Assignments}
	pt := &attemptHandlers{svc: d.Attempts}
	st := &settingsHandlers{organizer: d.Organizer}
	uploads := UserRateLimit(newRateLimiter[int64](uploadRateLimit, uploadRateWindow, d.Now))
	imports := UserRateLimit(newRateLimiter[int64](importRateLimit, uploadRateWindow, d.Now))

	r := chi.NewRouter()
	r.Use(RequestID(d.Logger), RealIP(d.TrustedProxies), AccessLog, Recoverer, SecurityHeaders)

	r.Get("/healthz", healthz(d))
	r.Get("/readyz", readyz(d))

	r.Route("/api/v1", func(api chi.Router) {
		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, apierr.ErrNotFound)
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, apierr.ErrMethodNotAllowed)
		})
		api.Use(CSRF(d.PublicURL))
		if d.Auth != nil {
			api.Use(Session(d.Auth, cookie))
		}

		api.Post("/auth/login", ah.login)
		api.Post("/auth/link", ah.link)

		api.Group(func(a chi.Router) {
			a.Use(RequireAuth)
			// Доступно и до обязательной смены пароля (FR-AU-8).
			a.Post("/auth/logout", ah.logout)
			a.Get("/me", ah.me)
			a.With(RequireFullSession).Put("/me/password", ah.changePassword)

			// Интерфейс тестируемого: доступно и сессии по ссылке (FR-AS-4). Всё остальное
			// ей закрыто — новые маршруты добавляйте ниже RequireFullSession.
			own := a.With(RequirePasswordChanged)
			own.Put("/me/preferences", ah.preferences)
			own.Get("/me/profile", nh.myProfile)
			own.Get("/me/assignments", nh.mine)
			own.Get("/me/results", rh.mine)
			own.Get("/me/results/export", rh.mineExport)
			own.Get("/me/certificates/{certificateId}/pdf", rh.myCertificatePDF)
			// Прохождение (разд. 4.9): своё проверяет сервис в каждом запросе.
			own.Post("/me/assignments/{assignmentId}/attempts", pt.start)
			// Частота — на пару «пользователь + попытка» (FR-AC-10).
			paced := own.With(AttemptRateLimit(newRateLimiter[attemptKey](attemptRate, attemptRateWindow, d.Now)))
			paced.Get("/me/attempts/{attemptId}", pt.state)
			paced.Post("/me/attempts/{attemptId}/questions/{position}/issue", pt.issue)
			paced.Put("/me/attempts/{attemptId}/questions/{position}/answer", pt.answer)
			paced.Post("/me/attempts/{attemptId}/questions/{position}/skip", pt.skip)
			paced.Put("/me/attempts/{attemptId}/questions/{position}/flag", pt.flag)
			paced.Post("/me/attempts/{attemptId}/finish", pt.finish)
			paced.Get("/me/attempts/{attemptId}/result", pt.result)
			own.With(AttemptRateLimit(newRateLimiter[attemptKey](imageRate, attemptRateWindow, d.Now))).
				Get("/me/attempts/{attemptId}/questions/{position}/images/{n}", pt.image)

			a = a.With(RequireFullSession, RequirePasswordChanged)
			a.Get("/auth/sessions", ah.sessions)
			a.Delete("/auth/sessions/{sessionId}", ah.revokeSession)
			a.Post("/auth/sessions/revoke-others", ah.revokeOthers)

			// Сессии пользователя: администратор — любого, менеджер — тестируемых своих
			// клиентов; кто кому доступен, решает сервис.
			a.Get("/users/{userId}/sessions", uh.sessions)
			a.Delete("/users/{userId}/sessions", uh.revokeAll)
			a.Delete("/users/{userId}/sessions/{sessionId}", uh.revokeSession)

			a.Group(func(adm chi.Router) {
				adm.Use(RequirePerm(auth.PermUsersManage))
				adm.Get("/users", uh.list)
				adm.Post("/users", uh.create)
				adm.Get("/users/{userId}", uh.get)
				adm.Put("/users/{userId}", uh.update)
				adm.Put("/users/{userId}/password", uh.resetPassword)
			})

			// Реквизиты и логотип организатора (FR-RE-7); права (settings.manage) проверяет сервис,
			// логотип читает любой сотрудник — он в шапке админки.
			a.Get("/settings/organizer", st.getOrganizer)
			a.Put("/settings/organizer", st.updateOrganizer)
			a.Get("/settings/organizer/logo", st.getLogo)
			a.With(uploads).Put("/settings/organizer/logo", st.putLogo)
			a.Delete("/settings/organizer/logo", st.deleteLogo)
			a.Get("/settings/organizer/sample", st.sample)
			a.Get("/settings/certificates", st.getCertificateSettings)
			a.Put("/settings/certificates", st.updateCertificateSettings)

			// Клиенты (FR-CL-1…3): права и область видимости проверяет сервис —
			// читать может и методист, менеджер видит только своих клиентов.
			a.Get("/clients", ch.list)
			a.Post("/clients", ch.create)
			a.Get("/clients/{clientId}", ch.get)
			a.Put("/clients/{clientId}", ch.update)
			a.Delete("/clients/{clientId}", ch.remove)
			a.Get("/clients/{clientId}/managers", ch.managers)
			// Сотрудники клиентов (FR-CL-4, FR-CL-7, FR-CL-8).
			a.Get("/clients/{clientId}/examinees", eh.list)
			a.Post("/clients/{clientId}/examinees/generate", eh.generate)
			a.Get("/examinees", eh.listAll)
			a.Get("/examinees/{examineeId}", eh.get)
			a.Put("/examinees/{examineeId}", eh.update)
			a.Post("/examinees/{examineeId}/job-history", eh.addJob)
			a.Put("/examinees/{examineeId}/password", eh.resetPassword)
			// Проекты (FR-PT-1): ведут администратор и менеджер, методист читает.
			a.Get("/projects", ph.list)
			a.Post("/projects", ph.create)
			a.Get("/projects/{projectId}", ph.get)
			a.Put("/projects/{projectId}", ph.update)
			a.Delete("/projects/{projectId}", ph.remove)
			// Справочник ПО и версий (FR-PT-7, решение 71): ведут администратор и менеджер.
			a.Get("/software", sh.list)
			a.Post("/software", sh.create)
			a.Get("/software/{softwareId}", sh.get)
			a.Put("/software/{softwareId}", sh.update)
			a.Delete("/software/{softwareId}", sh.remove)
			a.Post("/software/{softwareId}/versions", sh.createVersion)
			a.Put("/software-versions/{versionId}", sh.updateVersion)
			a.Delete("/software-versions/{versionId}", sh.removeVersion)
			a.Get("/topics", th.list)
			a.Post("/topics", th.create)
			a.Get("/topics/{topicId}", th.get)
			a.Put("/topics/{topicId}", th.update)
			a.Delete("/topics/{topicId}", th.remove)
			a.Get("/questions", qh.list)
			a.Post("/questions", qh.create)
			a.Post("/questions/bulk", qh.bulk)
			a.Get("/questions/{questionId}", qh.get)
			a.Put("/questions/{questionId}", qh.update)
			a.Delete("/questions/{questionId}", qh.remove)
			a.Post("/questions/{questionId}/clone", qh.clone)
			a.Get("/questions/{questionId}/history", qh.history)
			// Тестирования (FR-T-*): права и область видимости проверяет сервис.
			a.Get("/tests", xh.list)
			a.Post("/tests", xh.create)
			a.Post("/tests/preview", xh.preview)
			a.Get("/tests/{testId}", xh.get)
			a.Put("/tests/{testId}", xh.update)
			a.Delete("/tests/{testId}", xh.remove)
			a.Post("/tests/{testId}/publish", xh.transition(xh.svc.Publish))
			a.Post("/tests/{testId}/unpublish", xh.transition(xh.svc.Unpublish))
			a.Post("/tests/{testId}/archive", xh.transition(xh.svc.Archive))
			a.Post("/tests/{testId}/restore", xh.transition(xh.svc.Restore))
			a.Post("/tests/{testId}/copy", xh.copyTest)
			a.Put("/tests/{testId}/certificates", xh.setCertificates)
			// Назначения (FR-AS-*).
			a.Get("/tests/{testId}/assignment-form", nh.form)
			a.Get("/assignments", nh.list)
			a.Post("/assignments", nh.create)
			a.Post("/assignments/extend", nh.extend)
			a.Post("/assignments/revoke", nh.bulk(nh.svc.Revoke))
			a.Post("/assignments/extra-attempt", nh.bulk(nh.svc.ExtraAttempt))
			a.Post("/assignments/{assignmentId}/link", nh.link(nh.svc.ReplaceLink))
			a.Delete("/assignments/{assignmentId}/link", nh.link(nh.svc.RevokeLink))
			// Отключение вопросов для клиента (FR-Q-10).
			a.Get("/clients/{clientId}/questions", qh.forClient)
			a.Put("/clients/{clientId}/questions/{questionId}/exclusion", qh.exclude(true))
			a.Delete("/clients/{clientId}/questions/{questionId}/exclusion", qh.exclude(false))
			a.Post("/questions/disable-impact", qh.disableImpact)
			// Импорт вопросов из XLSX и ZIP (FR-IMP-1…8).
			a.Get("/imports/template", mh.template)
			a.Get("/topics/{topicId}/export", mh.export)

			// Результаты (FR-R-1, FR-RP-3, FR-AC-9).
			a.Get("/attempts", rh.list)
			a.Get("/attempts/{attemptId}", rh.get)
			a.Get("/attempts/{attemptId}/export", rh.attemptExport)
			a.Get("/attempts/{attemptId}/events", rh.events)
			a.Post("/attempts/annul", rh.annul)
			a.Post("/attempts/{attemptId}/restore", rh.restore)
			a.Get("/reports/examinees/{examineeId}", rh.personal)
			a.Get("/reports/examinees/{examineeId}/export", rh.personalExport)
			a.Get("/reports/projects/{projectId}", rh.project)
			a.Get("/reports/projects/{projectId}/rows", rh.projectRows)
			a.Get("/reports/projects/{projectId}/export", rh.projectExport)
			a.Get("/reports/clients/{clientId}", rh.client)
			a.Get("/reports/tests/{testId}", rh.test)
			a.Get("/reports/tests/{testId}/questions", rh.questions)
			a.Get("/reports/tests/{testId}/export", rh.testExport)
			a.Get("/reports/tests/{testId}/protocol", rh.protocol)
			a.Get("/certificates", rh.certificates)
			a.Get("/certificates/{certificateId}/pdf", rh.certificatePDF)
			a.With(imports).Post("/imports", mh.upload)
			a.Get("/imports", mh.list)
			a.Get("/imports/{importId}", mh.get)
			a.Delete("/imports/{importId}", mh.cancel)
			a.Post("/imports/{importId}/commit", mh.commit)
			// Картинки вопросов (FR-IMG-1…4).
			a.With(uploads).Post("/images", ih.upload)
			a.Get("/images/{imageId}", ih.get)

			a.With(RequirePerm(auth.PermAPISpec)).Get("/openapi.yaml", openapiSpec)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, apierr.ErrNotFound)
	})
	return r
}

// healthz — для healthcheck в docker-compose: процесс жив и база отвечает.
func healthz(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			WriteError(w, r, apierr.ErrUnavailable.WithCause(err))
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": d.Version})
	}
}

// readyz сообщает о готовности: недоступная БД — 503; нехватка секций журнала событий не
// останавливает работу (события принимает защитная секция), поэтому 200 со статусом
// degraded и списком замечаний (FR-AC-13). Для мониторинга, не для healthcheck контейнера.
func readyz(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			WriteError(w, r, apierr.ErrUnavailable.WithCause(err))
			return
		}
		problems := []eventlog.Problem{}
		if d.Readiness != nil {
			ps, err := d.Readiness(ctx)
			if err != nil {
				WriteError(w, r, apierr.ErrUnavailable.WithCause(err))
				return
			}
			problems = append(problems, ps...)
		}
		status := "ok"
		if len(problems) > 0 {
			status = "degraded"
		}
		WriteJSON(w, http.StatusOK, map[string]any{"status": status, "version": d.Version, "problems": problems})
	}
}

// openapiSpec — спецификация для Swagger UI (NFR-M-1), только администратору.
func openapiSpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	_, _ = w.Write(api.Spec)
}

type clientIPKey struct{}

// RealIP определяет адрес клиента (ClientIP) и кладёт его в контекст и в лог.
func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := ClientIP(r, trusted)
			ctx := context.WithValue(r.Context(), clientIPKey{}, ip)
			ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("ip", ip.String()))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func clientIPFrom(ctx context.Context) netip.Addr {
	ip, ok := ctx.Value(clientIPKey{}).(netip.Addr)
	if !ok {
		return netip.IPv4Unspecified()
	}
	return ip
}
