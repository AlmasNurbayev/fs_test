package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Tests — тестирования проектов (FR-T-1, FR-T-2, FR-T-4, FR-T-15, FR-T-16, FR-OWN-2). Ведут
// администратор и менеджер (tests.manage, решения 82, 85) в пределах своих клиентов.
type Tests struct {
	auth *Auth
}

// NewTests создаёт сервис тестирований.
func NewTests(a *Auth) *Tests { return &Tests{auth: a} }

// TestInput — поля и правила из запроса.
type TestInput struct {
	repo.TestFields
	Rules []repo.TestRule
}

// RulePool — вопросы, подходящие одному правилу.
type RulePool struct {
	Needed int // с учётом правил по подтемам (neededByRule)
	repo.PoolCounts
}

// TestPool — сколько вопросов есть под правила тестирования (FR-T-16).
type TestPool struct {
	Rules        []RulePool
	TotalNeeded  int
	Total        repo.PoolCounts // без повторов между правилами
	ReserveRatio float64         // ниже Needed × ReserveRatio — предупреждение о повторах
}

// TestCard — тестирование с правилами и подсчётом вопросов.
type TestCard struct {
	Test  repo.Test
	Rules []repo.TestRule
	Pool  TestPool
}

func (s *Tests) allow(p *auth.Principal) error {
	if !p.Can(auth.PermTestsManage) {
		return apierr.ErrForbidden
	}
	return nil
}

// List — страница тестирований в области видимости.
func (s *Tests) List(ctx context.Context, p *auth.Principal, f repo.TestFilter) ([]repo.Test, int, error) {
	if err := s.allow(p); err != nil {
		return nil, 0, err
	}
	f.All, f.IDs = p.ClientScope()
	return repo.ListTests(ctx, s.auth.pool, f)
}

// visibleTest — тестирование своего клиента; чужое «не найдено» (IDOR).
func visibleTest(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Test, error) {
	t, err := repo.GetTest(ctx, q, id)
	if err != nil {
		return t, notFound(err)
	}
	if !p.CanSeeClient(t.ClientID) {
		return repo.Test{}, apierr.ErrNotFound
	}
	return t, nil
}

// visibleProject — проект своего клиента.
func visibleProject(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Project, error) {
	pr, err := repo.GetProject(ctx, q, id)
	if err != nil {
		return pr, notFound(err)
	}
	if !p.CanSeeClient(pr.ClientID) {
		return repo.Project{}, apierr.ErrNotFound
	}
	return pr, nil
}

// Get — тестирование с правилами и подсчётом.
func (s *Tests) Get(ctx context.Context, p *auth.Principal, id int64) (TestCard, error) {
	if err := s.allow(p); err != nil {
		return TestCard{}, err
	}
	t, err := visibleTest(ctx, s.auth.pool, p, id)
	if err != nil {
		return TestCard{}, err
	}
	return s.card(ctx, s.auth.pool, t)
}

func (s *Tests) card(ctx context.Context, q db.DBTX, t repo.Test) (TestCard, error) {
	c := TestCard{Test: t}
	var err error
	if c.Rules, err = repo.TestRules(ctx, q, t.ID); err != nil {
		return c, err
	}
	paths, err := rulePaths(ctx, q, c.Rules)
	if err != nil {
		return c, err
	}
	c.Pool, err = s.pool(ctx, q, t.ClientID, t.SoftwareVersionID, c.Rules, paths)
	return c, err
}

// rulePaths — для каждого правила темы от корня до его темы.
func rulePaths(ctx context.Context, q db.DBTX, rules []repo.TestRule) ([][]int64, error) {
	paths := make([][]int64, len(rules))
	for i, r := range rules {
		path, err := repo.TopicPath(ctx, q, r.TopicID)
		if err != nil {
			return nil, err
		}
		for _, t := range path {
			paths[i] = append(paths[i], t.ID)
		}
	}
	return paths, nil
}

func (s *Tests) pool(ctx context.Context, q db.DBTX, clientID int64, versionID *int64, rules []repo.TestRule, paths [][]int64) (TestPool, error) {
	ratio, err := s.auth.settings.ReserveRatio(ctx)
	if err != nil {
		return TestPool{}, err
	}
	counts, err := repo.CountPool(ctx, q, clientID, versionID, rules)
	if err != nil {
		return TestPool{}, err
	}
	out := TestPool{Rules: make([]RulePool, len(rules)), Total: counts.Total, ReserveRatio: ratio}
	for i, n := range neededByRule(rules, paths) {
		out.Rules[i] = RulePool{Needed: n, PoolCounts: counts.Rules[i]}
		out.TotalNeeded += rules[i].QuestionCount
	}
	return out, nil
}

// checkRuleTopics проверяет темы правил (FR-OWN-2, FR-ARC-2): библиотека или клиент проекта,
// ветка не в архиве. Тема чужого для пользователя клиента — как несуществующая.
func checkRuleTopics(ctx context.Context, q db.DBTX, p *auth.Principal, clientID int64, rules []repo.TestRule) ([][]int64, error) {
	errs := map[string]string{}
	paths := make([][]int64, len(rules))
	for i, r := range rules {
		t, err := repo.GetTopic(ctx, q, r.TopicID)
		switch {
		case errors.Is(err, repo.ErrNotFound) || (err == nil && !canSeeOwner(p, t.OwnerClientID)):
			errs[ruleField(i, "topic_id")] = "invalid"
			continue
		case err != nil:
			return nil, err
		case t.OwnerClientID != nil && *t.OwnerClientID != clientID:
			errs[ruleField(i, "topic_id")] = "foreign_owner"
			continue
		}
		path, err := repo.TopicPath(ctx, q, r.TopicID)
		if err != nil {
			return nil, err
		}
		if !branchActive(path) {
			errs[ruleField(i, "topic_id")] = "topic_archived"
		}
		for _, step := range path {
			paths[i] = append(paths[i], step.ID)
		}
	}
	if len(errs) > 0 {
		return nil, apierr.FieldErrors(errs)
	}
	return paths, nil
}

// checkTestVersion — версия ПО существует; архивную нельзя выбрать заново (FR-ARC-2).
func checkTestVersion(ctx context.Context, q db.DBTX, id, was *int64) error {
	if id == nil {
		return nil
	}
	fail := func(code string) error {
		return apierr.FieldErrors(map[string]string{"software_version_id": code})
	}
	v, err := repo.GetVersion(ctx, q, *id)
	if errors.Is(err, repo.ErrNotFound) {
		return fail("invalid")
	}
	if err != nil || samePtr(id, was) {
		return err
	}
	sw, err := repo.GetSoftware(ctx, q, v.SoftwareID)
	if err != nil {
		return err
	}
	if !v.IsActive || !sw.IsActive {
		return fail("archived")
	}
	return nil
}

// Preview — подсчёт вопросов для ещё не сохранённых правил (FR-T-16): автор видит, на каких
// языках вопросов хватает, до того как отметить их.
func (s *Tests) Preview(ctx context.Context, p *auth.Principal, projectID int64, versionID *int64, rules []repo.TestRule) (TestPool, error) {
	if err := s.allow(p); err != nil {
		return TestPool{}, err
	}
	pr, err := visibleProject(ctx, s.auth.pool, p, projectID)
	if err != nil {
		return TestPool{}, err
	}
	if errs := checkRuleShape(rules, 0); len(errs) > 0 {
		return TestPool{}, apierr.FieldErrors(errs)
	}
	if versionID != nil {
		if _, err := repo.GetVersion(ctx, s.auth.pool, *versionID); err != nil {
			return TestPool{}, apierr.FieldErrors(map[string]string{"software_version_id": "invalid"})
		}
	}
	paths, err := checkRuleTopics(ctx, s.auth.pool, p, pr.ClientID, rules)
	if err != nil {
		return TestPool{}, err
	}
	return s.pool(ctx, s.auth.pool, pr.ClientID, versionID, rules, paths)
}

// prepare проверяет правила и достаточность вопросов перед сохранением (FR-T-4, FR-T-16).
func (s *Tests) prepare(ctx context.Context, q db.DBTX, p *auth.Principal, clientID int64, in TestInput) error {
	paths, err := checkRuleTopics(ctx, q, p, clientID, in.Rules)
	if err != nil {
		return err
	}
	counts, err := repo.CountPool(ctx, q, clientID, in.SoftwareVersionID, in.Rules)
	if err != nil {
		return err
	}
	if short := shortages(in.TestFields, in.Rules, neededByRule(in.Rules, paths), counts); len(short) > 0 {
		return apierr.ErrNotEnoughQuestions.WithDetails(map[string]any{"shortages": short})
	}
	return nil
}

func normalizeTestInput(in *TestInput) error {
	errs := normalizeTest(&in.TestFields)
	for k, v := range checkRuleShape(in.Rules, 1) {
		errs[k] = v
	}
	if len(errs) > 0 {
		return apierr.FieldErrors(errs)
	}
	return nil
}

// Create заводит черновик тестирования в действующем проекте (решение 78).
func (s *Tests) Create(ctx context.Context, p *auth.Principal, projectID int64, in TestInput) (TestCard, error) {
	if err := s.allow(p); err != nil {
		return TestCard{}, err
	}
	if _, err := visibleProject(ctx, s.auth.pool, p, projectID); err != nil {
		return TestCard{}, err
	}
	if err := normalizeTestInput(&in); err != nil {
		return TestCard{}, err
	}
	var out TestCard
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		// Блокировка упорядочивает создание с архивацией проекта.
		if err := repo.LockProject(ctx, tx, projectID); err != nil {
			return notFound(err)
		}
		pr, err := visibleProject(ctx, tx, p, projectID)
		if err != nil {
			return err
		}
		if !pr.IsActive {
			return apierr.ErrProjectArchived
		}
		if err := checkTestVersion(ctx, tx, in.SoftwareVersionID, nil); err != nil {
			return err
		}
		if err := s.prepare(ctx, tx, p, pr.ClientID, in); err != nil {
			return err
		}
		id, err := repo.CreateTest(ctx, tx, pr.ID, pr.ClientID, in.TestFields, p.UserID)
		if err != nil {
			return err
		}
		if err := repo.ReplaceTestRules(ctx, tx, id, pr.ClientID, in.Rules); err != nil {
			return err
		}
		t, err := repo.GetTest(ctx, tx, id)
		if err != nil {
			return err
		}
		out, err = s.card(ctx, tx, t)
		return err
	})
	return out, err
}

// Update меняет тестирование, которое ещё не назначалось (FR-T-14).
func (s *Tests) Update(ctx context.Context, p *auth.Principal, id int64, in TestInput) (TestCard, error) {
	if err := s.allow(p); err != nil {
		return TestCard{}, err
	}
	if _, err := visibleTest(ctx, s.auth.pool, p, id); err != nil {
		return TestCard{}, err
	}
	if err := normalizeTestInput(&in); err != nil {
		return TestCard{}, err
	}
	now := s.auth.now()
	var out TestCard
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockTest(ctx, tx, id); err != nil {
			return notFound(err)
		}
		cur, err := visibleTest(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if cur.FirstAssignedAt != nil {
			return apierr.ErrTestAssigned
		}
		if err := checkTestVersion(ctx, tx, in.SoftwareVersionID, cur.SoftwareVersionID); err != nil {
			return err
		}
		if err := s.prepare(ctx, tx, p, cur.ClientID, in); err != nil {
			return err
		}
		updated, err := repo.UpdateTest(ctx, tx, id, in.TestFields, now)
		if err != nil {
			return err
		}
		if !updated {
			return apierr.ErrTestAssigned
		}
		if err := repo.ReplaceTestRules(ctx, tx, id, cur.ClientID, in.Rules); err != nil {
			return err
		}
		t, err := repo.GetTest(ctx, tx, id)
		if err != nil {
			return err
		}
		out, err = s.card(ctx, tx, t)
		return err
	})
	return out, err
}
