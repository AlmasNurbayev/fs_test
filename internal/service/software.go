package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// MaxVersionNumber — верхняя граница мажора, минора и релиза (sort_key в базе рассчитан
// на числа меньше 10 000, решение 71).
const MaxVersionNumber = 9999

// Software — справочник ПО и версий (FR-PT-7). Ведут администратор и менеджер
// (catalog.manage); читают все сотрудники организатора: версии нужны в тестированиях и отчётах.
type Software struct {
	auth *Auth
}

// NewSoftware создаёт сервис справочника ПО.
func NewSoftware(a *Auth) *Software { return &Software{auth: a} }

// SoftwareInput — поля ПО из запроса.
type SoftwareInput struct {
	repo.SoftwareFields
	IsActive bool
}

// VersionInput — номер новой версии.
type VersionInput struct {
	Major, Minor, Release int
}

// VersionLabel — версия для показа: «3.1.25», при релизе 0 — «3.1» (решение 71).
func VersionLabel(major, minor, release int) string {
	if release == 0 {
		return fmt.Sprintf("%d.%d", major, minor)
	}
	return fmt.Sprintf("%d.%d.%d", major, minor, release)
}

func canReadSoftware(p *auth.Principal) bool {
	return p.Can(auth.PermCatalogManage) || p.Can(auth.PermTestsManage) || p.Can(auth.PermClientsManage)
}

func normalizeSoftware(f *repo.SoftwareFields) map[string]string {
	errs := map[string]string{}
	f.Name = requiredText(errs, "name", f.Name, 200)
	f.ShortName = requiredText(errs, "short_name", f.ShortName, 50)
	return errs
}

// inUse переводит нарушение внешнего ключа при удалении в «используется».
func inUse(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation
		return apierr.ErrSoftwareInUse.WithCause(err)
	}
	return notFound(err)
}

// List — страница справочника ПО.
func (s *Software) List(ctx context.Context, p *auth.Principal, f repo.SoftwareFilter) ([]repo.Software, int, error) {
	if !canReadSoftware(p) {
		return nil, 0, apierr.ErrForbidden
	}
	f.Query = strings.TrimSpace(f.Query)
	return repo.ListSoftware(ctx, s.auth.pool, f)
}

// Get — ПО и его версии по возрастанию номера.
func (s *Software) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Software, []repo.SoftwareVersion, error) {
	if !canReadSoftware(p) {
		return repo.Software{}, nil, apierr.ErrForbidden
	}
	sw, err := repo.GetSoftware(ctx, s.auth.pool, id)
	if err != nil {
		return sw, nil, notFound(err)
	}
	vs, err := repo.ListVersions(ctx, s.auth.pool, id)
	return sw, vs, err
}

// Create добавляет ПО.
func (s *Software) Create(ctx context.Context, p *auth.Principal, f repo.SoftwareFields) (repo.Software, error) {
	if !p.Can(auth.PermCatalogManage) {
		return repo.Software{}, apierr.ErrForbidden
	}
	if errs := normalizeSoftware(&f); len(errs) > 0 {
		return repo.Software{}, apierr.FieldErrors(errs)
	}
	id, err := repo.CreateSoftware(ctx, s.auth.pool, f)
	if err != nil {
		return repo.Software{}, err
	}
	return repo.GetSoftware(ctx, s.auth.pool, id)
}

// Update меняет ПО; is_active: false — архив: ПО не предлагается в новых вопросах и тестированиях,
// а то, что на него уже ссылается, не меняется.
func (s *Software) Update(ctx context.Context, p *auth.Principal, id int64, in SoftwareInput) (repo.Software, error) {
	if !p.Can(auth.PermCatalogManage) {
		return repo.Software{}, apierr.ErrForbidden
	}
	if errs := normalizeSoftware(&in.SoftwareFields); len(errs) > 0 {
		return repo.Software{}, apierr.FieldErrors(errs)
	}
	if err := repo.UpdateSoftware(ctx, s.auth.pool, id, in.SoftwareFields, in.IsActive, s.auth.now()); err != nil {
		return repo.Software{}, notFound(err)
	}
	return repo.GetSoftware(ctx, s.auth.pool, id)
}

// Delete удаляет ПО без версий, вопросов и тестирований; иначе — архивация.
func (s *Software) Delete(ctx context.Context, p *auth.Principal, id int64) error {
	if !p.Can(auth.PermCatalogManage) {
		return apierr.ErrForbidden
	}
	return inUse(repo.DeleteSoftware(ctx, s.auth.pool, id))
}

// CreateVersion добавляет версию ПО. Тройка номеров уникальна в пределах ПО
// (software_versions_number_uq → already_exists).
func (s *Software) CreateVersion(ctx context.Context, p *auth.Principal, softwareID int64, in VersionInput) (repo.SoftwareVersion, error) {
	if !p.Can(auth.PermCatalogManage) {
		return repo.SoftwareVersion{}, apierr.ErrForbidden
	}
	errs := map[string]string{}
	for field, v := range map[string]int{"major": in.Major, "minor": in.Minor, "release": in.Release} {
		if v < 0 || v > MaxVersionNumber {
			errs[field] = "invalid"
		}
	}
	if len(errs) > 0 {
		return repo.SoftwareVersion{}, apierr.FieldErrors(errs)
	}
	if _, err := repo.GetSoftware(ctx, s.auth.pool, softwareID); err != nil {
		return repo.SoftwareVersion{}, notFound(err)
	}
	id, err := repo.CreateVersion(ctx, s.auth.pool, softwareID, in.Major, in.Minor, in.Release)
	if err != nil {
		return repo.SoftwareVersion{}, err
	}
	return repo.GetVersion(ctx, s.auth.pool, id)
}

// SetVersionActive архивирует версию или возвращает её из архива. Номера версии не меняются:
// ошибочную неиспользованную версию удаляют и заводят заново.
func (s *Software) SetVersionActive(ctx context.Context, p *auth.Principal, id int64, active bool) (repo.SoftwareVersion, error) {
	if !p.Can(auth.PermCatalogManage) {
		return repo.SoftwareVersion{}, apierr.ErrForbidden
	}
	if err := repo.SetVersionActive(ctx, s.auth.pool, id, active); err != nil {
		return repo.SoftwareVersion{}, notFound(err)
	}
	return repo.GetVersion(ctx, s.auth.pool, id)
}

// DeleteVersion удаляет версию, на которую не ссылаются вопросы и тестирования.
func (s *Software) DeleteVersion(ctx context.Context, p *auth.Principal, id int64) error {
	if !p.Can(auth.PermCatalogManage) {
		return apierr.ErrForbidden
	}
	return inUse(repo.DeleteVersion(ctx, s.auth.pool, id))
}
