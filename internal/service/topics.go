package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Topics — темы банка вопросов (FR-PT-1a…4). Ведут администратор и менеджер (catalog.manage,
// решение 85); менеджер, ограниченный списком клиентов, — библиотеку и своих клиентов (FR-ROLE-2).
//
// Архивация (решение 72, FR-ARC-2): признак ставится только самой теме, её подтемы архивны
// через родителя, вопросы не меняются. Поэтому возврат темы восстанавливает ветку как была.
type Topics struct {
	auth *Auth
}

// NewTopics создаёт сервис тем.
func NewTopics(a *Auth) *Topics { return &Topics{auth: a} }

// TopicInput — поля темы из запроса изменения.
type TopicInput struct {
	repo.TopicFields
	IsActive bool
}

// TopicCard — тема с путём от корня и количеством вопросов по версиям ПО (FR-PT-3).
type TopicCard struct {
	Topic            repo.Topic
	Path             []repo.TopicRef // темы выше, от корня; без самой темы
	Versions         []repo.TopicVersionCount
	NoSoftwareTotal  int
	NoSoftwareActive int
	ArchivedByParent bool // в архиве одна из тем выше
}

func canReadTopics(p *auth.Principal) bool {
	return p.Can(auth.PermCatalogManage) || p.Can(auth.PermTestsManage) || p.Can(auth.PermClientsManage)
}

func ownerKey(clientID *int64) int64 {
	if clientID == nil {
		return 0
	}
	return *clientID
}

func normalizeTopic(f *repo.TopicFields) map[string]string {
	errs := map[string]string{}
	f.Name = requiredText(errs, "name", f.Name, 200)
	f.NameKK = optionalText(errs, "name_kk", f.NameKK, 200)
	f.Description = optionalText(errs, "description", f.Description, 2000)
	return errs
}

// canSeeOwner — материал клиента виден только в области видимости пользователя (FR-ROLE-2).
func canSeeOwner(p *auth.Principal, clientID *int64) bool {
	return clientID == nil || p.CanSeeClient(*clientID)
}

// List — дерево тем владельца (clientID == nil — библиотека организатора, FR-PT-2).
func (s *Topics) List(ctx context.Context, p *auth.Principal, clientID, softwareID *int64) ([]repo.Topic, error) {
	if !canReadTopics(p) {
		return nil, apierr.ErrForbidden
	}
	if !canSeeOwner(p, clientID) {
		return nil, apierr.ErrNotFound
	}
	if clientID != nil {
		if _, err := repo.GetClient(ctx, s.auth.pool, *clientID); err != nil {
			return nil, notFound(err)
		}
	}
	return repo.ListTopics(ctx, s.auth.pool, ownerKey(clientID), softwareID)
}

// get — тема, если её владелец в области видимости; чужая — «не найдена» (IDOR).
func (s *Topics) get(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Topic, error) {
	t, err := repo.GetTopic(ctx, q, id)
	if err != nil {
		return t, notFound(err)
	}
	if !canSeeOwner(p, t.OwnerClientID) {
		return repo.Topic{}, apierr.ErrNotFound
	}
	return t, nil
}

// Get — карточка темы.
func (s *Topics) Get(ctx context.Context, p *auth.Principal, id int64) (TopicCard, error) {
	if !canReadTopics(p) {
		return TopicCard{}, apierr.ErrForbidden
	}
	t, err := s.get(ctx, s.auth.pool, p, id)
	if err != nil {
		return TopicCard{}, err
	}
	c := TopicCard{Topic: t}
	path, err := repo.TopicPath(ctx, s.auth.pool, id)
	if err != nil {
		return c, err
	}
	c.Path = path[:len(path)-1]
	c.ArchivedByParent = !branchActive(c.Path)
	if c.Versions, err = repo.TopicVersionCounts(ctx, s.auth.pool, id); err != nil {
		return c, err
	}
	c.NoSoftwareTotal, c.NoSoftwareActive, err = repo.TopicNoSoftwareCount(ctx, s.auth.pool, id)
	return c, err
}

// branchActive — все темы пути активны (тема не в архиве через родителя).
func branchActive(path []repo.TopicRef) bool {
	for _, t := range path {
		if !t.IsActive {
			return false
		}
	}
	return true
}

// checkParent проверяет нового родителя темы id (0 — тема ещё не создана): тот же владелец
// (FR-PT-1a), не сама тема и не её потомок, ветка не в архиве (решение 72).
func checkParent(ctx context.Context, q db.DBTX, p *auth.Principal, id, parentID int64, owner *int64) error {
	parent, err := repo.GetTopic(ctx, q, parentID)
	if errors.Is(err, repo.ErrNotFound) || (err == nil && !canSeeOwner(p, parent.OwnerClientID)) {
		return apierr.FieldErrors(map[string]string{"parent_id": "invalid"})
	}
	if err != nil {
		return err
	}
	if ownerKey(parent.OwnerClientID) != ownerKey(owner) {
		return apierr.FieldErrors(map[string]string{"parent_id": "foreign_owner"})
	}
	path, err := repo.TopicPath(ctx, q, parentID)
	if err != nil {
		return err
	}
	for _, t := range path {
		if t.ID == id {
			return apierr.FieldErrors(map[string]string{"parent_id": "cycle"})
		}
	}
	if !branchActive(path) {
		return apierr.ErrTopicParentArchived
	}
	return nil
}

// Create заводит тему. С родителем владелец берётся у родителя; клиент-владелец должен
// быть активен (FR-ARC-1).
func (s *Topics) Create(ctx context.Context, p *auth.Principal, owner *int64, f repo.TopicFields) (repo.Topic, error) {
	if !p.Can(auth.PermCatalogManage) {
		return repo.Topic{}, apierr.ErrForbidden
	}
	if errs := normalizeTopic(&f); len(errs) > 0 {
		return repo.Topic{}, apierr.FieldErrors(errs)
	}
	var t repo.Topic
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if f.ParentID != nil {
			parent, err := repo.GetTopic(ctx, tx, *f.ParentID)
			if err != nil && !errors.Is(err, repo.ErrNotFound) {
				return err
			}
			if err == nil && owner == nil && canSeeOwner(p, parent.OwnerClientID) {
				owner = parent.OwnerClientID
			}
		}
		if !canSeeOwner(p, owner) {
			return apierr.ErrNotFound
		}
		if owner != nil {
			if err := lockActiveClient(ctx, tx, *owner); err != nil {
				return err
			}
		}
		if f.ParentID != nil {
			if err := checkParent(ctx, tx, p, 0, *f.ParentID, owner); err != nil {
				return err
			}
		}
		id, err := repo.CreateTopic(ctx, tx, owner, f)
		if err != nil {
			return err
		}
		t, err = repo.GetTopic(ctx, tx, id)
		return err
	})
	return t, err
}

// Update меняет тему: название, описание, родителя (перенос только внутри владельца, без
// циклов) и признак активности (решение 72).
func (s *Topics) Update(ctx context.Context, p *auth.Principal, id int64, in TopicInput) (repo.Topic, error) {
	if !p.Can(auth.PermCatalogManage) {
		return repo.Topic{}, apierr.ErrForbidden
	}
	if errs := normalizeTopic(&in.TopicFields); len(errs) > 0 {
		return repo.Topic{}, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	var t repo.Topic
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		cur, err := s.get(ctx, tx, p, id)
		if err != nil {
			return err
		}
		moved := !sameID(cur.ParentID, in.ParentID)
		restored := !cur.IsActive && in.IsActive
		if restored && cur.OwnerClientID != nil {
			if err := lockActiveClient(ctx, tx, *cur.OwnerClientID); err != nil {
				return err
			}
		}
		if moved {
			if err := repo.LockOwnerTopics(ctx, tx, ownerKey(cur.OwnerClientID)); err != nil {
				return err
			}
		}
		if (moved || restored) && in.ParentID != nil {
			if err := checkParent(ctx, tx, p, id, *in.ParentID, cur.OwnerClientID); err != nil {
				return err
			}
		}
		if err := repo.UpdateTopic(ctx, tx, id, in.TopicFields, in.IsActive, now); err != nil {
			return notFound(err)
		}
		t, err = repo.GetTopic(ctx, tx, id)
		return err
	})
	return t, err
}

func sameID(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// Delete удаляет тему без подтем, вопросов, импортов и правил тестирований; иначе — архив (FR-PT-4).
func (s *Topics) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if !p.Can(auth.PermCatalogManage) {
		return apierr.ErrForbidden
	}
	if _, err := s.get(ctx, s.auth.pool, p, id); err != nil {
		return err
	}
	err := repo.DeleteTopic(ctx, s.auth.pool, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation
		return apierr.ErrTopicInUse.WithCause(err)
	}
	return notFound(err)
}
