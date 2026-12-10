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
}

// NewReports создаёт сервис результатов.
func NewReports(a *Auth) *Reports { return &Reports{auth: a} }

// Названия отчётов в журнале просмотров (report_access_log.report_type).
const (
	ReportAttempts      = "attempts"
	ReportAttempt       = "attempt"
	ReportAttemptEvents = "attempt_events"
)

// log пишет просмотр на экране в журнал (FR-RA-3).
func (s *Reports) log(ctx context.Context, p *auth.Principal, m ClientMeta, report string, params map[string]any) error {
	r := repo.ReportAccess{UserID: p.UserID, Report: report, Params: params, Format: "screen", At: s.auth.now()}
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
	out := AttemptReview{AttemptRow: a, Questions: questions, ShowCorrect: p.Can(auth.PermAttemptCorrect)}
	if !out.ShowCorrect {
		for i := range out.Questions {
			q := &out.Questions[i]
			q.Explanation, q.ExplanationKK = nil, nil
			for j := range q.Options {
				q.Options[j].Correct = false
			}
		}
	}
	return out, s.log(ctx, p, m, ReportAttempt, map[string]any{"attempt_id": id})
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
