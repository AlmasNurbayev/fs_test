package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Projects — проекты клиентов (FR-PT-1). Ведут администратор и менеджер в пределах своих
// клиентов (FR-ROLE-2); методист видит все проекты, но не меняет их (решение 26): проекты
// нужны ему для тестов.
type Projects struct {
	auth *Auth
}

// NewProjects создаёт сервис проектов.
func NewProjects(a *Auth) *Projects { return &Projects{auth: a} }

// ProjectInput — поля проекта из запроса.
type ProjectInput struct {
	repo.ProjectFields
	IsActive bool
}

func canReadProjects(p *auth.Principal) bool {
	return p.Can(auth.PermClientsManage) || p.Can(auth.PermTestsManage)
}

func normalizeProject(f *repo.ProjectFields) map[string]string {
	errs := map[string]string{}
	f.Code = requiredText(errs, "code", f.Code, 50)
	f.Name = requiredText(errs, "name", f.Name, 200)
	f.Description = optionalText(errs, "description", f.Description, 2000)
	return errs
}

// List — страница проектов в области видимости пользователя; f.ClientID — один клиент.
func (s *Projects) List(ctx context.Context, p *auth.Principal, f repo.ProjectFilter) ([]repo.Project, int, error) {
	if !canReadProjects(p) {
		return nil, 0, apierr.ErrForbidden
	}
	if f.ClientID != 0 && !p.CanSeeClient(f.ClientID) {
		return nil, 0, apierr.ErrNotFound
	}
	f.All, f.IDs = p.ClientScope()
	f.Query = strings.TrimSpace(f.Query)
	return repo.ListProjects(ctx, s.auth.pool, f)
}

// get — проект, если его клиент в области видимости; чужой проект «не найден» (IDOR).
func (s *Projects) get(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Project, error) {
	pr, err := repo.GetProject(ctx, q, id)
	if err != nil {
		return pr, notFound(err)
	}
	if !p.CanSeeClient(pr.ClientID) {
		return repo.Project{}, apierr.ErrNotFound
	}
	return pr, nil
}

// Get — проект по ID.
func (s *Projects) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Project, error) {
	if !canReadProjects(p) {
		return repo.Project{}, apierr.ErrForbidden
	}
	return s.get(ctx, s.auth.pool, p, id)
}

// lockActiveClient блокирует строку клиента до конца транзакции и проверяет, что клиент
// активен: проект заводят и возвращают из архива только у активного клиента (FR-PT-1).
// Блокировка упорядочивает это с архивацией клиента, которая архивирует его проекты.
func lockActiveClient(ctx context.Context, tx pgx.Tx, clientID int64) error {
	c, err := repo.GetClientForUpdate(ctx, tx, clientID)
	if err != nil {
		return notFound(err)
	}
	if !c.IsActive {
		return apierr.ErrClientArchived
	}
	return nil
}

// Create заводит проект активного клиента.
func (s *Projects) Create(ctx context.Context, p *auth.Principal, clientID int64, f repo.ProjectFields) (repo.Project, error) {
	if !p.Can(auth.PermClientsManage) {
		return repo.Project{}, apierr.ErrForbidden
	}
	if !p.CanSeeClient(clientID) {
		return repo.Project{}, apierr.ErrNotFound
	}
	if errs := normalizeProject(&f); len(errs) > 0 {
		return repo.Project{}, apierr.FieldErrors(errs)
	}
	var pr repo.Project
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := lockActiveClient(ctx, tx, clientID); err != nil {
			return err
		}
		id, err := repo.CreateProject(ctx, tx, clientID, f)
		if err != nil {
			return err
		}
		pr, err = repo.GetProject(ctx, tx, id)
		return err
	})
	return pr, err
}

// Update меняет проект; is_active: false — архивация. Вернуть проект из архива можно,
// только если его клиент активен.
func (s *Projects) Update(ctx context.Context, p *auth.Principal, id int64, in ProjectInput) (repo.Project, error) {
	if !p.Can(auth.PermClientsManage) {
		return repo.Project{}, apierr.ErrForbidden
	}
	if errs := normalizeProject(&in.ProjectFields); len(errs) > 0 {
		return repo.Project{}, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	var pr repo.Project
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		cur, err := s.get(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if !cur.IsActive && in.IsActive {
			if err := lockActiveClient(ctx, tx, cur.ClientID); err != nil {
				return err
			}
		}
		if err := repo.UpdateProject(ctx, tx, id, in.ProjectFields, in.IsActive, now); err != nil {
			return notFound(err)
		}
		pr, err = repo.GetProject(ctx, tx, id)
		return err
	})
	return pr, err
}

// Delete удаляет проект физически, только если в нём нет тестов; иначе — архивация.
func (s *Projects) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if !p.Can(auth.PermClientsManage) {
		return apierr.ErrForbidden
	}
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if _, err := s.get(ctx, tx, p, id); err != nil {
			return err
		}
		err := repo.DeleteProject(ctx, tx, id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation
			return apierr.ErrProjectInUse.WithCause(err)
		}
		return notFound(err)
	})
}
