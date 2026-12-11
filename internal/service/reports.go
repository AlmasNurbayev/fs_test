package service

import (
	"context"
	"time"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Reports — результаты для сотрудников: список попыток и детализация (FR-R-1, FR-RP-3).
// Право — по матрице 4.10.3, область видимости — по клиентам (FR-RA-2, решение 114): чужая
// попытка для пользователя не существует. Каждый просмотр пишется в журнал (FR-RA-3).
type Reports struct {
	auth *Auth
	docs *Documents
}

// NewReports создаёт сервис результатов; docs — выгрузки в PDF и XLSX.
func NewReports(a *Auth, docs *Documents) *Reports { return &Reports{auth: a, docs: docs} }

// Названия отчётов в журнале просмотров (report_access_log.report_type).
const (
	ReportAttempts      = "attempts"
	ReportAttempt       = "attempt"
	ReportAttemptEvents = "attempt_events"
)

// log пишет просмотр на экране в журнал (FR-RA-3).
func (s *Reports) log(ctx context.Context, p *auth.Principal, m ClientMeta, report string, params map[string]any) error {
	return s.logAs(ctx, p, m, report, params, "screen")
}

// logAs — запись в журнал просмотров и выгрузок с форматом: screen, pdf или xlsx (FR-RA-3).
func (s *Reports) logAs(ctx context.Context, p *auth.Principal, m ClientMeta, report string, params map[string]any, format string) error {
	r := repo.ReportAccess{UserID: p.UserID, Report: report, Params: params, Format: format, At: s.auth.now()}
	if m.IP.IsValid() {
		r.IP = &m.IP
	}
	return repo.LogReportAccess(ctx, s.auth.pool, r)
}

// Attempts — страница попыток в области видимости пользователя (FR-R-1).
func (s *Reports) Attempts(ctx context.Context, p *auth.Principal, m ClientMeta, f repo.AttemptFilter) ([]repo.AttemptRow, int, error) {
	if !p.Can(auth.PermReportPersonal) {
		return nil, 0, apierr.ErrForbidden
	}
	f.All, f.IDs = p.ClientScope()
	list, total, err := repo.ListAttempts(ctx, s.auth.pool, f)
	if err != nil {
		return nil, 0, err
	}
	return list, total, s.log(ctx, p, m, ReportAttempts, attemptFilterParams(f))
}

// attemptFilterParams — заданные фильтры списка для журнала просмотров.
func attemptFilterParams(f repo.AttemptFilter) map[string]any {
	out := map[string]any{}
	for name, id := range map[string]int64{"client_id": f.ClientID, "project_id": f.ProjectID, "test_id": f.TestID,
		"assignment_id": f.AssignmentID, "examinee_id": f.ExamineeID} {
		if id != 0 {
			out[name] = id
		}
	}
	for name, v := range map[string]string{"training_group": f.TrainingGroup, "q": f.Query, "status": f.Status} {
		if v != "" {
			out[name] = v
		}
	}
	for name, v := range map[string]*time.Time{"from": f.From, "to": f.To} {
		if v != nil {
			out[name] = v.UTC()
		}
	}
	for name, v := range map[string]*bool{"passed": f.Passed, "annulled": f.Annulled} {
		if v != nil {
			out[name] = *v
		}
	}
	return out
}

// AttemptReview — детализация попытки (FR-RP-3). ShowCorrect — видны ли правильные ответы
// (право «Правильные ответы», у менеджера есть — решение 85); без него признаки правильности
// и пояснения не отдаются.
type AttemptReview struct {
	repo.AttemptRow
	Questions   []repo.ReviewQuestion
	ShowCorrect bool
	// История аннулирования и его отмен (FR-AN-2).
	Annulments []repo.AnnulmentRow
	// Сертификат попытки, в том числе недействительный (FR-RE-6); nil — нет.
	Certificate *repo.Certificate
}

// visibleAttempt — попытка, которую пользователь может видеть; чужая — «не найдена».
func (s *Reports) visibleAttempt(ctx context.Context, p *auth.Principal, id int64) (repo.AttemptRow, error) {
	a, err := repo.GetAttemptRow(ctx, s.auth.pool, id)
	if err != nil {
		return a, notFound(err)
	}
	if !p.CanSeeClient(a.ClientID) {
		return repo.AttemptRow{}, apierr.ErrNotFound
	}
	return a, nil
}

// Attempt — детализация попытки: вопросы в порядке выдачи на обоих языках, выбор
// тестируемого, баллы; язык попытки — в шапке (FR-LANG-7).
func (s *Reports) Attempt(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) (AttemptReview, error) {
	out, err := s.attemptData(ctx, p, id)
	if err != nil {
		return out, err
	}
	return out, s.log(ctx, p, m, ReportAttempt, map[string]any{"attempt_id": id})
}

// attemptData — детализация попытки с учётом прав, без записи в журнал.
func (s *Reports) attemptData(ctx context.Context, p *auth.Principal, id int64) (AttemptReview, error) {
	if !p.Can(auth.PermAttemptDetails) {
		return AttemptReview{}, apierr.ErrForbidden
	}
	a, err := s.visibleAttempt(ctx, p, id)
	if err != nil {
		return AttemptReview{}, err
	}
	questions, err := repo.ReviewQuestions(ctx, s.auth.pool, id)
	if err != nil {
		return AttemptReview{}, err
	}
	history, err := repo.AnnulmentHistory(ctx, s.auth.pool, id)
	if err != nil {
		return AttemptReview{}, err
	}
	cert, err := repo.AttemptCertificate(ctx, s.auth.pool, id)
	if err != nil {
		return AttemptReview{}, err
	}
	out := AttemptReview{AttemptRow: a, Questions: questions, ShowCorrect: p.Can(auth.PermAttemptCorrect),
		Annulments: history, Certificate: cert}
	if !out.ShowCorrect {
		for i := range out.Questions {
			q := &out.Questions[i]
			q.Explanation, q.ExplanationKK = nil, nil
			for j := range q.Options {
				q.Options[j].Correct = false
			}
		}
	}
	return out, nil
}

// AttemptEvents — журнал событий попытки (FR-AC-9): администратору и менеджеру по своим
// клиентам — для разбора спорных случаев.
func (s *Reports) AttemptEvents(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) ([]repo.AttemptEventRow, error) {
	if !p.Can(auth.PermAttemptEvents) {
		return nil, apierr.ErrForbidden
	}
	if _, err := s.visibleAttempt(ctx, p, id); err != nil {
		return nil, err
	}
	events, err := repo.AttemptEvents(ctx, s.auth.pool, id)
	if err != nil {
		return nil, err
	}
	return events, s.log(ctx, p, m, ReportAttemptEvents, map[string]any{"attempt_id": id})
}

// Отчёты этапа 6.2 в журнале просмотров.
const (
	ReportPersonal    = "personal"
	ReportProject     = "project"
	ReportProjectRows = "project_rows"
	ReportClient      = "client_summary"
	ReportMine        = "my_results"
)

// reportParams — заданные параметры отчёта для журнала просмотров.
func reportParams(f repo.ReportFilter) map[string]any {
	out := map[string]any{}
	for name, id := range map[string]int64{"client_id": f.ClientID, "project_id": f.ProjectID, "test_id": f.TestID,
		"examinee_id": f.ExamineeID} {
		if id != 0 {
			out[name] = id
		}
	}
	for name, v := range map[string]string{"training_group": f.TrainingGroup, "department": f.Department,
		"status": f.Status, "q": f.Query} {
		if v != "" {
			out[name] = v
		}
	}
	for name, v := range map[string]*time.Time{"from": f.From, "to": f.To} {
		if v != nil {
			out[name] = v.UTC()
		}
	}
	return out
}

// PersonalItem — назначение в персональном отчёте со всеми его попытками.
type PersonalItem struct {
	repo.Assignment
	Attempts []repo.AttemptRow
}

// PersonalReport — персональный отчёт (FR-RP-1): сотрудник и его назначения с попытками за
// период по проекту или по всем проектам; аннулированные — с пометкой (FR-AN-4).
func (s *Reports) PersonalReport(ctx context.Context, p *auth.Principal, m ClientMeta, examineeID int64, f repo.ReportFilter) (repo.Examinee, []PersonalItem, error) {
	x, items, err := s.personalData(ctx, p, examineeID, &f)
	if err != nil {
		return x, nil, err
	}
	return x, items, s.log(ctx, p, m, ReportPersonal, reportParams(f))
}

// personalData — данные персонального отчёта с учётом прав, без записи в журнал; f
// дополняется сотрудником и областью видимости.
func (s *Reports) personalData(ctx context.Context, p *auth.Principal, examineeID int64, f *repo.ReportFilter) (repo.Examinee, []PersonalItem, error) {
	if !p.Can(auth.PermReportPersonal) {
		return repo.Examinee{}, nil, apierr.ErrForbidden
	}
	x, err := repo.GetExaminee(ctx, s.auth.pool, examineeID)
	if err != nil {
		return x, nil, notFound(err)
	}
	if !p.CanSeeClient(x.ClientID) {
		return repo.Examinee{}, nil, apierr.ErrNotFound
	}
	f.ExamineeID, f.ClientID = examineeID, 0
	f.All, f.IDs = p.ClientScope()
	list, err := repo.PersonalAssignments(ctx, s.auth.pool, s.auth.now(), *f)
	if err != nil {
		return x, nil, err
	}
	ids := make([]int64, len(list))
	for i, a := range list {
		ids[i] = a.ID
	}
	attempts, err := repo.AttemptRowsOf(ctx, s.auth.pool, ids)
	if err != nil {
		return x, nil, err
	}
	byAssignment := map[int64][]repo.AttemptRow{}
	for _, a := range attempts {
		byAssignment[a.AssignmentID] = append(byAssignment[a.AssignmentID], a)
	}
	out := make([]PersonalItem, len(list))
	for i, a := range list {
		out[i] = PersonalItem{Assignment: a, Attempts: byAssignment[a.ID]}
	}
	return x, out, nil
}

// visibleProject — проект в области видимости пользователя; чужой — «не найден».
func (s *Reports) visibleProject(ctx context.Context, p *auth.Principal, id int64) (repo.Project, error) {
	pr, err := repo.GetProject(ctx, s.auth.pool, id)
	if err != nil {
		return pr, notFound(err)
	}
	if !p.CanSeeClient(pr.ClientID) {
		return repo.Project{}, apierr.ErrNotFound
	}
	return pr, nil
}

// ProjectSummary — сводка по проекту за период в разрезе тестирований (FR-RJ-1).
func (s *Reports) ProjectSummary(ctx context.Context, p *auth.Principal, m ClientMeta, projectID int64, f repo.ReportFilter) (repo.Project, []TestStats, TestStats, error) {
	if !p.Can(auth.PermReportProject) {
		return repo.Project{}, nil, TestStats{}, apierr.ErrForbidden
	}
	pr, err := s.visibleProject(ctx, p, projectID)
	if err != nil {
		return pr, nil, TestStats{}, err
	}
	f.ProjectID, f.ClientID = projectID, 0
	f.All, f.IDs = p.ClientScope()
	assignments, scores, err := repo.Stats(ctx, s.auth.pool, f)
	if err != nil {
		return pr, nil, TestStats{}, err
	}
	tests, total := aggregateStats(assignments, scores)
	return pr, tests, total, s.log(ctx, p, m, ReportProject, reportParams(f))
}

// ProjectRows — таблица тестируемых проекта (FR-RJ-2).
func (s *Reports) ProjectRows(ctx context.Context, p *auth.Principal, m ClientMeta, projectID int64, f repo.ReportFilter) ([]repo.ReportRow, int, error) {
	if !p.Can(auth.PermReportProject) {
		return nil, 0, apierr.ErrForbidden
	}
	if _, err := s.visibleProject(ctx, p, projectID); err != nil {
		return nil, 0, err
	}
	f.ProjectID, f.ClientID = projectID, 0
	f.All, f.IDs = p.ClientScope()
	list, total, err := repo.ReportRows(ctx, s.auth.pool, s.auth.now(), f)
	if err != nil {
		return nil, 0, err
	}
	return list, total, s.log(ctx, p, m, ReportProjectRows, reportParams(f))
}

// ClientSummary — сводка результатов клиента по тестированиям всех его проектов (FR-CL-6).
func (s *Reports) ClientSummary(ctx context.Context, p *auth.Principal, m ClientMeta, clientID int64, f repo.ReportFilter) ([]TestStats, TestStats, error) {
	if !p.Can(auth.PermReportProject) {
		return nil, TestStats{}, apierr.ErrForbidden
	}
	if !p.CanSeeClient(clientID) {
		return nil, TestStats{}, apierr.ErrNotFound
	}
	if _, err := repo.GetClient(ctx, s.auth.pool, clientID); err != nil {
		return nil, TestStats{}, notFound(err)
	}
	f.ClientID = clientID
	f.All, f.IDs = p.ClientScope()
	assignments, scores, err := repo.Stats(ctx, s.auth.pool, f)
	if err != nil {
		return nil, TestStats{}, err
	}
	tests, total := aggregateStats(assignments, scores)
	return tests, total, s.log(ctx, p, m, ReportClient, reportParams(f))
}

// MyResults — свой отчёт тестируемого (FR-RP-4): попытки с итогом в объёме настройки
// тестирования (FR-T-10); у аннулированной — только статус, без баллов и причины (FR-AN-5).
func (s *Reports) MyResults(ctx context.Context, p *auth.Principal, m ClientMeta) ([]repo.MyResult, error) {
	list, err := s.myResultsData(ctx, p)
	if err != nil {
		return nil, err
	}
	return list, s.log(ctx, p, m, ReportMine, nil)
}

// myResultsData — свои попытки в объёме FR-T-10, без записи в журнал.
func (s *Reports) myResultsData(ctx context.Context, p *auth.Principal) ([]repo.MyResult, error) {
	list, err := repo.MyResults(ctx, s.auth.pool, p.UserID, p.LinkAssignmentID, p.LinkID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		r := &list[i]
		if r.Status != AttemptFinished || r.Annulled || r.Visibility == ResultNone {
			r.Score, r.MaxScore, r.Percent, r.Passed = nil, nil, nil, nil
			// Сертификат выдаёт сдачу: без показа результата его не видно (решение 130).
			r.CertificateID, r.CertificateNumber = nil, nil
		}
	}
	return list, nil
}

// Отчёт по тестированию в журнале просмотров (решение 117).
const (
	ReportTest          = "test"
	ReportQuestionStats = "question_stats"
)

// visibleTest — тестирование в области видимости пользователя; чужое — «не найдено».
func (s *Reports) visibleTest(ctx context.Context, p *auth.Principal, id int64) (repo.Test, error) {
	x, err := repo.GetTest(ctx, s.auth.pool, id)
	if err != nil {
		return x, notFound(err)
	}
	if !p.CanSeeClient(x.ClientID) {
		return repo.Test{}, apierr.ErrNotFound
	}
	return x, nil
}

// TestSummary — сводка по одному тестированию (FR-RJ-7): то же, что строка сводки проекта, и
// учебные группы его назначений — для отбора (решение 129).
func (s *Reports) TestSummary(ctx context.Context, p *auth.Principal, m ClientMeta, testID int64, f repo.ReportFilter) (repo.Test, TestStats, []string, error) {
	if !p.Can(auth.PermReportProject) {
		return repo.Test{}, TestStats{}, nil, apierr.ErrForbidden
	}
	x, err := s.visibleTest(ctx, p, testID)
	if err != nil {
		return x, TestStats{}, nil, err
	}
	f.TestID, f.ProjectID, f.ClientID = testID, 0, 0
	f.All, f.IDs = p.ClientScope()
	assignments, scores, err := repo.Stats(ctx, s.auth.pool, f)
	if err != nil {
		return x, TestStats{}, nil, err
	}
	groups, err := repo.TestTrainingGroups(ctx, s.auth.pool, testID, f.All, f.IDs)
	if err != nil {
		return x, TestStats{}, nil, err
	}
	_, total := aggregateStats(assignments, scores)
	return x, total, groups, s.log(ctx, p, m, ReportTest, reportParams(f))
}

// QuestionStats — аналитика вопросов тестирования (FR-RJ-5): раскрывает правильные ответы,
// поэтому — только с правом «Аналитика вопросов».
func (s *Reports) QuestionStats(ctx context.Context, p *auth.Principal, m ClientMeta, testID int64, f repo.ReportFilter) ([]repo.QuestionStat, error) {
	if !p.Can(auth.PermReportQuestionStats) {
		return nil, apierr.ErrForbidden
	}
	if _, err := s.visibleTest(ctx, p, testID); err != nil {
		return nil, err
	}
	f.TestID, f.ProjectID, f.ClientID = testID, 0, 0
	f.All, f.IDs = p.ClientScope()
	list, err := repo.QuestionStats(ctx, s.auth.pool, f)
	if err != nil {
		return nil, err
	}
	sortQuestionStats(list)
	return list, s.log(ctx, p, m, ReportQuestionStats, reportParams(f))
}
