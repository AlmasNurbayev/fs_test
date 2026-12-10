package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Clients — справочник клиентов (FR-CL-1…3). Ведут администратор и менеджер, менеджер —
// в пределах своих клиентов (FR-ROLE-2); методист только читает: ему нужен выбор
// владельца материала (4.3.1).
type Clients struct {
	auth *Auth
}

// NewClients создаёт сервис клиентов.
func NewClients(a *Auth) *Clients { return &Clients{auth: a} }

// ClientInput — поля клиента из запроса.
type ClientInput struct {
	repo.ClientFields
	IsActive bool
}

func canReadClients(p *auth.Principal) bool {
	return p.Can(auth.PermClientsManage) || p.Can(auth.PermCatalogManage)
}

// normalize проверяет и приводит поля клиента; ошибки — по полям формы.
func normalizeClient(f *repo.ClientFields) map[string]string {
	errs := map[string]string{}
	f.Code = requiredText(errs, "code", f.Code, 50)
	f.Name = requiredText(errs, "name", f.Name, 200)
	f.INN = optionalText(errs, "inn", f.INN, 100)
	f.ContactName = optionalText(errs, "contact_name", f.ContactName, 200)
	f.Email = optionalEmail(errs, "email", f.Email)
	f.Phone = optionalText(errs, "phone", f.Phone, 50)
	f.Note = optionalText(errs, "note", f.Note, 2000)
	return errs
}

// List — страница клиентов в области видимости пользователя.
func (s *Clients) List(ctx context.Context, p *auth.Principal, f repo.ClientFilter) ([]repo.Client, int, error) {
	if !canReadClients(p) {
		return nil, 0, apierr.ErrForbidden
	}
	f.All, f.IDs = p.ClientScope()
	f.Query = strings.TrimSpace(f.Query)
	return repo.ListClients(ctx, s.auth.pool, f)
}

// Get — клиент по ID. Чужой клиент для пользователя не существует (защита от IDOR).
func (s *Clients) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Client, error) {
	if !canReadClients(p) {
		return repo.Client{}, apierr.ErrForbidden
	}
	if !p.CanSeeClient(id) {
		return repo.Client{}, apierr.ErrNotFound
	}
	c, err := repo.GetClient(ctx, s.auth.pool, id)
	return c, notFound(err)
}

// Create заводит клиента. Менеджеру, ограниченному списком клиентов, новый клиент
// добавляется в его список, иначе он не увидел бы свою же запись (FR-ROLE-2).
func (s *Clients) Create(ctx context.Context, p *auth.Principal, f repo.ClientFields) (repo.Client, error) {
	if !p.Can(auth.PermClientsManage) {
		return repo.Client{}, apierr.ErrForbidden
	}
	if errs := normalizeClient(&f); len(errs) > 0 {
		return repo.Client{}, apierr.FieldErrors(errs)
	}
	all, _ := p.ClientScope()
	var c repo.Client
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		id, err := repo.CreateClient(ctx, tx, f)
		if err != nil {
			return err
		}
		if !all {
			if err := repo.AddUserClient(ctx, tx, p.UserID, id); err != nil {
				return err
			}
		}
		c, err = repo.GetClient(ctx, tx, id)
		return err
	})
	return c, err
}

// Update меняет клиента. Архивация (is_active: false) архивирует его проекты
// и материалы в банке (FR-CL-3, FR-OWN-6), блокирует вход его сотрудников и завершает
// их сессии (решение 67); возврат из архива ничего из этого не восстанавливает.
func (s *Clients) Update(ctx context.Context, p *auth.Principal, id int64, in ClientInput) (repo.Client, error) {
	if !p.Can(auth.PermClientsManage) {
		return repo.Client{}, apierr.ErrForbidden
	}
	if !p.CanSeeClient(id) {
		return repo.Client{}, apierr.ErrNotFound
	}
	if errs := normalizeClient(&in.ClientFields); len(errs) > 0 {
		return repo.Client{}, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	var c repo.Client
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		cur, err := repo.GetClientForUpdate(ctx, tx, id)
		if err != nil {
			return notFound(err)
		}
		if err := repo.UpdateClient(ctx, tx, id, in.ClientFields, in.IsActive, now); err != nil {
			return notFound(err)
		}
		if cur.IsActive && !in.IsActive {
			if err := repo.ArchiveClientContent(ctx, tx, id, now); err != nil {
				return err
			}
			if err := repo.BlockClientExaminees(ctx, tx, id,
				repo.Revocation{By: &p.UserID, Reason: repo.RevokeUserBlocked, Now: now}); err != nil {
				return err
			}
		}
		c, err = repo.GetClient(ctx, tx, id)
		return err
	})
	return c, err
}

// Delete удаляет клиента физически, только если с ним ничего не связано (FR-CL-3):
// ни сотрудников, ни проектов, ни материалов. Иначе — архивация.
func (s *Clients) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if !p.Can(auth.PermClientsManage) {
		return apierr.ErrForbidden
	}
	if !p.CanSeeClient(id) {
		return apierr.ErrNotFound
	}
	return db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		last, err := repo.IsLastClientOfManager(ctx, tx, id)
		if err != nil {
			return err
		}
		if last {
			return apierr.ErrClientInUse.WithDetails(map[string]any{"reason": "last_manager_client"})
		}
		err = repo.DeleteClient(ctx, tx, id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation
			return apierr.ErrClientInUse.WithCause(err)
		}
		return notFound(err)
	})
}

// Managers — менеджеры, которые видят клиента: привязанные к нему и не ограниченные списком
// клиентов (решение 114). Привязки меняет администратор в карточке пользователя, поэтому и
// список — только ему.
func (s *Clients) Managers(ctx context.Context, p *auth.Principal, id int64) ([]repo.ClientManager, error) {
	if !p.Can(auth.PermUsersManage) {
		return nil, apierr.ErrForbidden
	}
	if _, err := repo.GetClient(ctx, s.auth.pool, id); err != nil {
		return nil, notFound(err)
	}
	return repo.ListClientManagers(ctx, s.auth.pool, id)
}

// requiredText — обязательная строка без пробелов по краям, не длиннее max символов.
func requiredText(errs map[string]string, field, v string, max int) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		errs[field] = "required"
	case utf8.RuneCountInString(v) > max:
		errs[field] = "too_long"
	}
	return v
}

// optionalText — необязательная строка: пустая становится nil.
func optionalText(errs map[string]string, field string, v *string, max int) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	if utf8.RuneCountInString(s) > max {
		errs[field] = "too_long"
	}
	return &s
}

// optionalEmail — необязательный e-mail с простой проверкой формата.
func optionalEmail(errs map[string]string, field string, v *string) *string {
	e := optionalText(errs, field, v, 254)
	if e != nil && (!strings.Contains(*e, "@") || strings.ContainsAny(*e, " \t\n")) {
		errs[field] = "invalid"
	}
	return e
}
