package service

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Assignments — назначения тестирований (FR-AS-1…7).
type Assignments struct {
	auth      *Auth
	tests     *Tests
	publicURL *url.URL // для одноразовых ссылок
}

// NewAssignments создаёт сервис назначений.
func NewAssignments(a *Auth, publicURL *url.URL) *Assignments {
	return &Assignments{auth: a, tests: NewTests(a), publicURL: publicURL}
}

// LinkURL — адрес одноразовой ссылки. Токен — во фрагменте: он не уходит на сервер вместе
// с адресом и не оседает в логах прокси.
func (s *Assignments) LinkURL(token string) string {
	return strings.TrimRight(s.publicURL.String(), "/") + "/link#" + token
}

func (s *Assignments) allow(p *auth.Principal) error {
	if !p.Can(auth.PermAssignmentsManage) {
		return apierr.ErrForbidden
	}
	return nil
}

// List — страница назначений в области видимости.
func (s *Assignments) List(ctx context.Context, p *auth.Principal, f repo.AssignmentFilter) ([]repo.Assignment, int, error) {
	if err := s.allow(p); err != nil {
		return nil, 0, err
	}
	f.All, f.IDs = p.ClientScope()
	now := s.auth.now()
	list, total, err := repo.ListAssignments(ctx, s.auth.pool, now, f)
	if err != nil {
		return nil, 0, err
	}
	return list, total, markShort(ctx, s.auth.pool, list, now)
}

// markShort отмечает назначения, по которым ещё можно начать попытку, но вопросов уже не
// хватает: их отключили после назначения (FR-T-4).
func markShort(ctx context.Context, q db.DBTX, list []repo.Assignment, now time.Time) error {
	short := map[int64]bool{}
	for i, a := range list {
		if a.RevokedAt != nil || a.InProgress || a.AttemptsLeft() == 0 || !a.EndsAt.After(now) {
			continue
		}
		is, known := short[a.TestID]
		if !known {
			t, err := repo.GetTest(ctx, q, a.TestID)
			if err != nil {
				return err
			}
			found, err := testShortages(ctx, q, t)
			if err != nil {
				return err
			}
			is = len(found) > 0
			short[a.TestID] = is
		}
		list[i].QuestionsShort = is
	}
	return nil
}

// AssignmentForm — что нужно форме назначения.
type AssignmentForm struct {
	TimeZone       string // пояс по умолчанию из настроек
	TrainingGroups []string
	MaxAttempts    int
	Examinees      []repo.Candidate
}

// Form — сотрудники клиента и значения по умолчанию для назначения тестирования.
func (s *Assignments) Form(ctx context.Context, p *auth.Principal, testID int64) (AssignmentForm, error) {
	var out AssignmentForm
	if err := s.allow(p); err != nil {
		return out, err
	}
	t, err := visibleTest(ctx, s.auth.pool, p, testID)
	if err != nil {
		return out, err
	}
	out.MaxAttempts = t.MaxAttempts
	if out.TimeZone, err = s.auth.settings.TimeZone(ctx); err != nil {
		return out, err
	}
	if out.TrainingGroups, err = repo.TrainingGroups(ctx, s.auth.pool, t.ProjectID); err != nil {
		return out, err
	}
	out.Examinees, err = repo.Candidates(ctx, s.auth.pool, t.ClientID, t.ID, s.auth.now(), maxCandidates)
	return out, err
}

// myLimit — сколько последних назначений видит тестируемый.
const myLimit = 200

// MyItem — назначение тестируемого с его состоянием.
type MyItem struct {
	repo.MyAssignment
	State  string
	Result *MyResultBrief // итог последней попытки, если она завершена
}

// MyResultBrief — итог последней завершённой попытки на карточке тестируемого (решение 120):
// баллы — только если их показывает настройка тестирования (FR-T-10), у аннулированной —
// только пометка (FR-AN-5); Review — есть разбор ошибок.
type MyResultBrief struct {
	Annulled bool
	Review   bool
	Score    *int64
	MaxScore *int64
	Percent  *int64
	Passed   *bool
}

// myResult — итог последней попытки в объёме FR-T-10; nil — попытки нет или она не завершена.
func myResult(a repo.MyAssignment) *MyResultBrief {
	if a.LastStatus == nil || *a.LastStatus != AttemptFinished {
		return nil
	}
	r := &MyResultBrief{Annulled: a.LastAnnulled}
	if a.LastAnnulled || a.Visibility == ResultNone {
		return r
	}
	r.Review = a.Visibility == ResultReview || a.Visibility == ResultReviewAnswers
	r.Score, r.MaxScore, r.Percent, r.Passed = a.LastScore, a.LastMaxScore, a.LastPercent, a.LastPassed
	return r
}

// MyProfile — свой профиль тестируемого для начальной страницы: ФИО, клиент, должность и
// подразделение (FR-AT-1) и название организатора для приветствия (решение 131). Права не
// нужны: выбирается только своё по учётной записи; у пользователя без записи сотрудника
// профиля нет — 404. Реквизиты организатора тестируемому не отдаются — только название.
type MyProfile struct {
	repo.Examinee
	OrganizerName string // пусто, если реквизиты не заданы
}

func (s *Assignments) MyProfile(ctx context.Context, p *auth.Principal) (MyProfile, error) {
	x, err := repo.ExamineeByUser(ctx, s.auth.pool, p.UserID)
	if errors.Is(err, repo.ErrNotFound) {
		return MyProfile{}, apierr.ErrNotFound
	}
	if err != nil {
		return MyProfile{}, err
	}
	var org OrganizerData
	if err := repo.GetSetting(ctx, s.auth.pool, repo.OrganizerKey, &org, false); err != nil && !errors.Is(err, repo.ErrNotFound) {
		return MyProfile{}, err
	}
	return MyProfile{x, strings.TrimSpace(org.Name)}, nil
}

// Mine — свои назначения (FR-AT-1). Права не нужны: выбирается только своё по учётной
// записи, а сессии по ссылке — только её назначение (FR-AS-4).
func (s *Assignments) Mine(ctx context.Context, p *auth.Principal) ([]MyItem, error) {
	list, err := repo.MyAssignments(ctx, s.auth.pool, p.UserID, p.LinkAssignmentID, p.LinkID, myLimit)
	if err != nil {
		return nil, err
	}
	now := s.auth.now()
	out := make([]MyItem, 0, len(list))
	for _, a := range list {
		out = append(out, MyItem{a, myState(a, now), myResult(a)})
	}
	return out, nil
}

// SkippedAssignee — кому назначение не создано и почему: blocked или already_assigned.
type SkippedAssignee struct {
	ExamineeID int64
	FullName   string
	Reason     string
}

// Create назначает опубликованное тестирование выбранным сотрудникам (FR-AS-1, FR-AS-2).
// Заблокированные и уже имеющие действующее назначение пропускаются. Черновик назначается
// только с Publish: он публикуется в той же транзакции, если назначение создано хотя бы
// одному сотруднику (решение 127).
func (s *Assignments) Create(ctx context.Context, p *auth.Principal, in AssignmentInput) ([]repo.Assignment, []SkippedAssignee, error) {
	if err := s.allow(p); err != nil {
		return nil, nil, err
	}
	if _, err := visibleTest(ctx, s.auth.pool, p, in.TestID); err != nil {
		return nil, nil, err
	}
	now := s.auth.now()
	var (
		created []repo.Assignment
		skipped []SkippedAssignee
	)
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockTest(ctx, tx, in.TestID); err != nil {
			return notFound(err)
		}
		t, err := visibleTest(ctx, tx, p, in.TestID)
		if err != nil {
			return err
		}
		if err := s.assignable(ctx, tx, p, t, in.Publish); err != nil {
			return err
		}
		terms, errs := normalizeAssignment(in, t.MaxAttempts, now)
		if len(errs) > 0 {
			return apierr.FieldErrors(errs)
		}
		people, err := repo.Assignees(ctx, tx, t.ID, in.ExamineeIDs, now)
		if err != nil {
			return err
		}
		// Чужого и несуществующего не различаем: чужие сотрудники не видны (IDOR, FR-AS-1).
		if len(people) != len(in.ExamineeIDs) {
			return apierr.FieldErrors(map[string]string{"examinee_ids": "invalid"})
		}
		for _, x := range people {
			if x.ClientID != t.ClientID {
				return apierr.FieldErrors(map[string]string{"examinee_ids": "invalid"})
			}
		}
		var ids []int64
		for _, x := range people {
			switch {
			case !x.IsActive:
				skipped = append(skipped, SkippedAssignee{x.ID, x.FullName, "blocked"})
				continue
			case x.Assigned:
				skipped = append(skipped, SkippedAssignee{x.ID, x.FullName, "already_assigned"})
				continue
			}
			id, err := repo.InsertAssignment(ctx, tx, repo.NewAssignment{
				TestID: t.ID, ClientID: t.ClientID, ExamineeID: x.ID, StartsAt: terms.StartsAt, EndsAt: terms.EndsAt,
				TimeZone: in.TimeZone, AccessMethod: in.AccessMethod, MaxAttempts: terms.MaxAttempts,
				TrainingGroup: terms.TrainingGroup, Comment: terms.Comment, CreatedBy: p.UserID, CreatedAt: now,
			})
			if err != nil {
				return err
			}
			if in.AccessMethod == AccessLink {
				if err := newLink(ctx, tx, id, p.UserID, now); err != nil {
					return err
				}
			}
			if err := audit(ctx, tx, p, "assignment.create", id, map[string]any{"test_id": t.ID, "examinee_id": x.ID}); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			return nil
		}
		if t.Status == TestDraft {
			if err := repo.SetTestStatus(ctx, tx, t.ID, TestPublished, now); err != nil {
				return err
			}
		}
		if err := repo.MarkTestAssigned(ctx, tx, t.ID, now); err != nil {
			return err
		}
		created, err = repo.AssignmentsByID(ctx, tx, now, ids)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return created, skipped, nil
}

// assignable — тестирование можно назначать: опубликовано (или черновик с publish и правом
// на тестирования, решение 127), проект действует, вопросов по-прежнему хватает. Последнее
// не даёт раздать ссылки, по которым нельзя начать; для черновика это и есть проверки публикации.
func (s *Assignments) assignable(ctx context.Context, tx pgx.Tx, p *auth.Principal, t repo.Test, publish bool) error {
	switch t.Status {
	case TestArchived:
		return apierr.ErrTestArchived
	case TestDraft:
		if !publish {
			return apierr.ErrTestNotPublished
		}
		if !p.Can(auth.PermTestsManage) {
			return apierr.ErrForbidden
		}
	}
	if _, err := activeProject(ctx, tx, p, t.ProjectID); err != nil {
		return err
	}
	rules, err := repo.TestRules(ctx, tx, t.ID)
	if err != nil {
		return err
	}
	ids, err := repo.TestQuestionIDs(ctx, tx, t.ID)
	if err != nil {
		return err
	}
	err = s.tests.prepare(ctx, tx, p, t.ClientID, TestInput{TestFields: t.TestFields, Rules: rules, QuestionIDs: ids})
	var apiErr *apierr.Error
	if errors.As(err, &apiErr) {
		return apierr.ErrTestNotReady.WithCause(err)
	}
	return err
}

func newLink(ctx context.Context, tx pgx.Tx, assignmentID, userID int64, now time.Time) error {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return err
	}
	return repo.InsertAccessLink(ctx, tx, assignmentID, token, hash, userID, now)
}

// revocation — чем помечаются сессии, открытые по отозванной ссылке.
func revocation(p *auth.Principal, now time.Time) repo.Revocation {
	return repo.Revocation{By: &p.UserID, Reason: revokerReason(p), Now: now}
}

func audit(ctx context.Context, tx pgx.Tx, p *auth.Principal, action string, id int64, diff map[string]any) error {
	return repo.WriteAudit(ctx, tx, repo.AuditEntry{UserID: p.UserID, Action: action, Entity: "assignment", EntityID: id, Diff: diff})
}

// change выполняет действие над назначениями целиком: если хотя бы одно не подходит, не
// меняется ничего, а причины возвращаются по каждому (assignments_rejected).
func (s *Assignments) change(ctx context.Context, p *auth.Principal, action string, ids []int64, newEnds time.Time,
	apply func(tx pgx.Tx, list []repo.Assignment, now time.Time) error) ([]repo.Assignment, error) {
	if err := s.allow(p); err != nil {
		return nil, err
	}
	if code := checkIDs(ids); code != "" {
		return nil, apierr.FieldErrors(map[string]string{"assignment_ids": code})
	}
	now := s.auth.now()
	var out []repo.Assignment
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockAssignmentTests(ctx, tx, ids); err != nil {
			return err
		}
		list, err := repo.AssignmentsByID(ctx, tx, now, ids)
		if err != nil {
			return err
		}
		found := make(map[int64]repo.Assignment, len(list))
		for _, a := range list {
			if p.CanSeeClient(a.ClientID) {
				found[a.ID] = a
			}
		}
		var problems []BulkProblem
		for _, id := range ids {
			a, ok := found[id]
			code := "not_found"
			if ok {
				code = assignmentProblem(action, a, newEnds, now)
			}
			if code != "" {
				problems = append(problems, BulkProblem{id, code})
			}
		}
		if len(problems) > 0 {
			return apierr.ErrAssignmentsRejected.WithDetails(map[string]any{"items": problems})
		}
		if err := apply(tx, list, now); err != nil {
			return err
		}
		out, err = repo.AssignmentsByID(ctx, tx, now, ids)
		return err
	})
	return out, err
}

// Revoke отзывает назначения и их ссылки (FR-AS-6); повтор ничего не меняет.
func (s *Assignments) Revoke(ctx context.Context, p *auth.Principal, ids []int64) ([]repo.Assignment, error) {
	tm, err := s.auth.timing(ctx)
	if err != nil {
		return nil, err
	}
	return s.change(ctx, p, actionRevoke, ids, time.Time{}, func(tx pgx.Tx, list []repo.Assignment, now time.Time) error {
		var live []int64
		for _, a := range list {
			if a.RevokedAt == nil {
				live = append(live, a.ID)
			}
		}
		if err := repo.RevokeAssignments(ctx, tx, live, p.UserID, now); err != nil {
			return err
		}
		// Идущая попытка завершается (FR-AS-6). Порядок блокировок: назначение, попытка, ссылка.
		if err := s.closeAttempts(ctx, tx, live, FinishAdmin, false, tm, actor{session: &p.SessionID}); err != nil {
			return err
		}
		if err := repo.RevokeAccessLinks(ctx, tx, live, revocation(p, now)); err != nil {
			return err
		}
		for _, id := range live {
			if err := audit(ctx, tx, p, "assignment.revoke", id, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

// closeAttempts завершает идущие попытки назначений; onlyOverdue — только те, чьё время вышло.
func (s *Assignments) closeAttempts(ctx context.Context, tx pgx.Tx, ids []int64, reason string, onlyOverdue bool, tm timing, who actor) error {
	active, err := repo.ActiveAttempts(ctx, tx, ids)
	if err != nil {
		return err
	}
	for _, id := range active {
		a, err := repo.LockAttempt(ctx, tx, id)
		if err != nil {
			return err
		}
		now := s.auth.now()
		if a.Status != AttemptInProgress || (onlyOverdue && !overdue(now, a.DeadlineAt, tm.grace)) {
			continue
		}
		if err := closeAttempt(ctx, tx, a, reason, now, tm, who); err != nil {
			return err
		}
	}
	return nil
}

// Extend переносит срок на более поздний (FR-AS-7).
func (s *Assignments) Extend(ctx context.Context, p *auth.Principal, ids []int64, endsAt, timeZone string) ([]repo.Assignment, error) {
	if err := s.allow(p); err != nil {
		return nil, err
	}
	loc, ok := loadZone(timeZone)
	if !ok {
		return nil, apierr.FieldErrors(map[string]string{"time_zone": "invalid"})
	}
	ends, code := parseDeadline(endsAt, loc, s.auth.now())
	if code != "" {
		return nil, apierr.FieldErrors(map[string]string{"ends_at": code})
	}
	tm, err := s.auth.timing(ctx)
	if err != nil {
		return nil, err
	}
	return s.change(ctx, p, actionExtend, ids, ends, func(tx pgx.Tx, list []repo.Assignment, now time.Time) error {
		if err := repo.ExtendAssignments(ctx, tx, ids, ends, timeZone); err != nil {
			return err
		}
		// Попытка, время которой уже вышло, продлением не открывается заново (FR-AC-6).
		if err := s.closeAttempts(ctx, tx, ids, FinishTimeout, true, tm, actor{}); err != nil {
			return err
		}
		if err := repo.RecalcDeadlines(ctx, tx, ids); err != nil {
			return err
		}
		if err := repo.ShiftLinkSessions(ctx, tx, ids, linkResultWindow, tm.sessionMax, now); err != nil {
			return err
		}
		for _, a := range list {
			if err := audit(ctx, tx, p, "assignment.extend", a.ID, map[string]any{
				"from": a.EndsAt.UTC(), "to": ends.UTC(), "time_zone": timeZone,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// ExtraAttempt выдаёт ещё одну попытку тем, кто использовал все (FR-AS-6); при доступе по
// ссылке — с новой ссылкой.
func (s *Assignments) ExtraAttempt(ctx context.Context, p *auth.Principal, ids []int64) ([]repo.Assignment, error) {
	return s.change(ctx, p, actionExtra, ids, time.Time{}, func(tx pgx.Tx, list []repo.Assignment, now time.Time) error {
		if err := repo.AddExtraAttempt(ctx, tx, ids); err != nil {
			return err
		}
		for _, a := range list {
			if a.AccessMethod == AccessLink {
				if err := newLink(ctx, tx, a.ID, p.UserID, now); err != nil {
					return err
				}
			}
			if err := audit(ctx, tx, p, "assignment.extra_attempt", a.ID, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

// one — действие над одним назначением: чужое и несуществующее «не найдено».
func (s *Assignments) one(ctx context.Context, p *auth.Principal, action string, id int64,
	apply func(tx pgx.Tx, a repo.Assignment, now time.Time) error) (repo.Assignment, error) {
	if err := s.allow(p); err != nil {
		return repo.Assignment{}, err
	}
	client, err := repo.ClientOfAssignment(ctx, s.auth.pool, id)
	if err != nil {
		return repo.Assignment{}, notFound(err)
	}
	if !p.CanSeeClient(client) {
		return repo.Assignment{}, apierr.ErrNotFound
	}
	list, err := s.change(ctx, p, action, []int64{id}, time.Time{}, func(tx pgx.Tx, list []repo.Assignment, now time.Time) error {
		return apply(tx, list[0], now)
	})
	if err != nil {
		return repo.Assignment{}, err
	}
	return list[0], nil
}

// ReplaceLink выдаёт новую ссылку вместо прежней, число попыток не меняется (FR-AS-6).
func (s *Assignments) ReplaceLink(ctx context.Context, p *auth.Principal, id int64) (repo.Assignment, error) {
	return s.one(ctx, p, actionNewLink, id, func(tx pgx.Tx, _ repo.Assignment, now time.Time) error {
		if err := repo.RevokeAccessLinks(ctx, tx, []int64{id}, revocation(p, now)); err != nil {
			return err
		}
		if err := newLink(ctx, tx, id, p.UserID, now); err != nil {
			return err
		}
		return audit(ctx, tx, p, "assignment.link_replace", id, nil)
	})
}

// RevokeLink отзывает неиспользованную ссылку (FR-AS-6); повтор ничего не меняет.
func (s *Assignments) RevokeLink(ctx context.Context, p *auth.Principal, id int64) (repo.Assignment, error) {
	return s.one(ctx, p, actionRevokeLink, id, func(tx pgx.Tx, a repo.Assignment, now time.Time) error {
		if a.LinkID == nil {
			return nil
		}
		if err := repo.RevokeAccessLinks(ctx, tx, []int64{id}, revocation(p, now)); err != nil {
			return err
		}
		return audit(ctx, tx, p, "assignment.link_revoke", id, nil)
	})
}
