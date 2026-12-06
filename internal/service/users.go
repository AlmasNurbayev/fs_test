package service

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Users — пользователи и роли (FR-AU-5, FR-ROLE-1, FR-ROLE-2). Только администратор.
type Users struct {
	auth *Auth
}

// NewUsers создаёт сервис пользователей.
func NewUsers(a *Auth) *Users { return &Users{auth: a} }

var loginPattern = regexp.MustCompile(`^[A-Za-z0-9._@-]{3,64}$`)

// UserFields — изменяемые поля сотрудника.
type UserFields struct {
	FullName  string
	Email     *string
	Roles     []auth.Role
	ClientIDs []int64
}

// NewUserInput — создание сотрудника.
type NewUserInput struct {
	UserFields
	Login    string
	Password *string // nil — сгенерировать
}

// UpdateUserInput — изменение сотрудника.
type UpdateUserInput struct {
	UserFields
	IsActive bool
}

func requireAdmin(p *auth.Principal) error {
	if !p.Can(auth.PermUsersManage) {
		return apierr.ErrForbidden
	}
	return nil
}

// normalize проверяет и приводит поля; ошибки — по полям формы.
func (f *UserFields) normalize(errs map[string]string) {
	f.FullName = strings.TrimSpace(f.FullName)
	if f.FullName == "" {
		errs["full_name"] = "required"
	} else if utf8.RuneCountInString(f.FullName) > 200 {
		errs["full_name"] = "too_long"
	}
	if f.Email != nil {
		e := strings.TrimSpace(*f.Email)
		switch {
		case e == "":
			f.Email = nil
		case len(e) > 254 || !strings.Contains(e, "@") || strings.ContainsAny(e, " \t\n"):
			errs["email"] = "invalid"
		default:
			f.Email = &e
		}
	}
	if len(f.Roles) == 0 {
		errs["roles"] = "required"
	}
	for _, r := range f.Roles {
		if !r.IsStaff() {
			errs["roles"] = "invalid"
		}
	}
	slices.Sort(f.Roles)
	f.Roles = slices.Compact(f.Roles)
	slices.Sort(f.ClientIDs)
	f.ClientIDs = slices.Compact(f.ClientIDs)
	if len(f.ClientIDs) > 0 && !slices.Contains(f.Roles, auth.RoleManager) {
		errs["client_ids"] = "manager_only" // ограничение по клиентам — только у менеджера (FR-ROLE-2)
	}
	for _, id := range f.ClientIDs {
		if id < 1 {
			errs["client_ids"] = "invalid"
		}
	}
}

// List — список пользователей.
func (s *Users) List(ctx context.Context, p *auth.Principal, f repo.UserFilter) ([]repo.User, int, error) {
	if err := requireAdmin(p); err != nil {
		return nil, 0, err
	}
	if f.Limit < 1 || f.Limit > 200 {
		f.Limit = 50
	}
	f.Offset = max(f.Offset, 0)
	f.Query = strings.TrimSpace(f.Query)
	f.WithoutExaminees = true // тестируемые — на странице сотрудников клиентов
	return repo.ListUsers(ctx, s.auth.pool, f)
}

// Get — пользователь по ID.
func (s *Users) Get(ctx context.Context, p *auth.Principal, id int64) (repo.User, error) {
	if err := requireAdmin(p); err != nil {
		return repo.User{}, err
	}
	u, err := repo.GetUser(ctx, s.auth.pool, id)
	return u, notFound(err)
}

// Create заводит сотрудника. Возвращает сгенерированный пароль, если он не был задан.
func (s *Users) Create(ctx context.Context, p *auth.Principal, in NewUserInput) (repo.User, string, error) {
	if err := requireAdmin(p); err != nil {
		return repo.User{}, "", err
	}
	// Пароль задал или увидел администратор — сотрудник меняет его при первом входе (FR-AU-8).
	return s.create(ctx, in, true)
}

// CreateAdmin заводит администратора без проверки прав — для команды api create-admin.
// mustChange — потребовать смену пароля при первом входе (FR-AU-8).
func (s *Users) CreateAdmin(ctx context.Context, login, fullName string, password *string, mustChange bool) (repo.User, string, error) {
	return s.create(ctx, NewUserInput{
		UserFields: UserFields{FullName: fullName, Roles: []auth.Role{auth.RoleAdmin}},
		Login:      login, Password: password,
	}, mustChange)
}

// ErrAdminExists — первый администратор не создан: активный администратор уже есть.
var ErrAdminExists = errors.New("активный администратор уже есть")

// BootstrapAdmin создаёт первого администратора из переменных окружения, только если
// в базе нет ни одного активного администратора; пароль нужно сменить при первом входе
// (FR-AU-8). Существующих пользователей не трогает.
func (s *Users) BootstrapAdmin(ctx context.Context, login, fullName, password string) (repo.User, error) {
	ok, err := repo.HasActiveAdmin(ctx, s.auth.pool)
	if err != nil {
		return repo.User{}, err
	}
	if ok {
		return repo.User{}, ErrAdminExists
	}
	u, _, err := s.CreateAdmin(ctx, login, fullName, &password, true)
	return u, err
}

func (s *Users) create(ctx context.Context, in NewUserInput, mustChange bool) (repo.User, string, error) {
	policy, err := s.auth.settings.Policy(ctx)
	if err != nil {
		return repo.User{}, "", err
	}
	errs := map[string]string{}
	in.Login = strings.TrimSpace(in.Login)
	if !loginPattern.MatchString(in.Login) {
		errs["login"] = "invalid"
	}
	in.normalize(errs)
	if in.Password != nil {
		switch err := auth.ValidatePassword(*in.Password, policy.PasswordMinLength); {
		case errors.Is(err, auth.ErrPasswordTooLong):
			errs["password"] = "too_long"
		case err != nil:
			errs["password"] = "too_short"
		}
	}
	if len(errs) > 0 {
		details := map[string]any{"fields": errs}
		if errs["password"] == "too_short" {
			details["min_length"] = policy.PasswordMinLength
		}
		return repo.User{}, "", apierr.ErrValidation.WithDetails(details)
	}

	generated := ""
	password := ""
	if in.Password != nil {
		password = *in.Password
	} else {
		if generated, err = auth.GeneratePassword(policy.GeneratedPasswordLength); err != nil {
			return repo.User{}, "", err
		}
		password = generated
	}
	hash, err := s.auth.hash(ctx, password)
	if err != nil {
		return repo.User{}, "", err
	}

	var u repo.User
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		id, err := repo.CreateUser(ctx, tx, repo.NewUser{
			Login: in.Login, FullName: in.FullName, Email: in.Email, PasswordHash: hash,
			MustChangePassword: mustChange,
		})
		if err != nil {
			return err
		}
		if err := repo.SetRoles(ctx, tx, id, in.Roles); err != nil {
			return err
		}
		if err := repo.SetClients(ctx, tx, id, in.ClientIDs); err != nil {
			return err
		}
		u, err = repo.GetUser(ctx, tx, id)
		return err
	})
	return u, generated, err
}

// Update меняет сотрудника. Блокировка отзывает все его сессии (FR-AU-7).
func (s *Users) Update(ctx context.Context, p *auth.Principal, id int64, in UpdateUserInput) (repo.User, error) {
	if err := requireAdmin(p); err != nil {
		return repo.User{}, err
	}
	errs := map[string]string{}
	in.normalize(errs)
	if len(errs) > 0 {
		return repo.User{}, apierr.FieldErrors(errs)
	}
	isAdmin := slices.Contains(in.Roles, auth.RoleAdmin)
	if id == p.UserID && (!isAdmin || !in.IsActive) {
		return repo.User{}, apierr.ErrSelfModify
	}

	now := s.auth.now()
	var u repo.User
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		admins, err := repo.LockActiveAdmins(ctx, tx)
		if err != nil {
			return err
		}
		cur, err := repo.GetUser(ctx, tx, id)
		if err != nil {
			return notFound(err)
		}
		if err := ensureStaff(cur); err != nil {
			return err
		}
		if slices.Contains(admins, id) && (!isAdmin || !in.IsActive) && len(admins) == 1 {
			return apierr.ErrLastAdmin
		}
		if err := repo.UpdateUserFields(ctx, tx, id, in.FullName, in.Email, in.IsActive, now); err != nil {
			return notFound(err)
		}
		if err := repo.SetRoles(ctx, tx, id, in.Roles); err != nil {
			return err
		}
		if err := repo.SetClients(ctx, tx, id, in.ClientIDs); err != nil {
			return err
		}
		if cur.IsActive && !in.IsActive {
			if _, err := repo.RevokeUserSessions(ctx, tx, id, 0,
				repo.Revocation{By: &p.UserID, Reason: repo.RevokeUserBlocked, Now: now}); err != nil {
				return err
			}
		}
		u, err = repo.GetUser(ctx, tx, id)
		return err
	})
	return u, err
}

// ResetPassword задаёт пароль сотруднику и отзывает все его сессии (FR-AU-7).
// Возвращает сгенерированный пароль, если он не был задан.
func (s *Users) ResetPassword(ctx context.Context, p *auth.Principal, id int64, password *string) (string, error) {
	if err := requireAdmin(p); err != nil {
		return "", err
	}
	policy, err := s.auth.settings.Policy(ctx)
	if err != nil {
		return "", err
	}
	generated := ""
	if password == nil {
		if generated, err = auth.GeneratePassword(policy.GeneratedPasswordLength); err != nil {
			return "", err
		}
		password = &generated
	} else if err := passwordPolicyError("password", *password, policy); err != nil {
		return "", err
	}
	cur, err := repo.GetUser(ctx, s.auth.pool, id)
	if err != nil {
		return "", notFound(err)
	}
	if err := ensureStaff(cur); err != nil {
		return "", err
	}
	hash, err := s.auth.hash(ctx, *password)
	if err != nil {
		return "", err
	}
	now := s.auth.now()
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		// Чужой пароль задал администратор — его нужно сменить при входе (FR-AU-8).
		if err := repo.SetPasswordHash(ctx, tx, id, hash, id != p.UserID, now); err != nil {
			return notFound(err)
		}
		except := int64(0)
		if id == p.UserID {
			except = p.SessionID // свою текущую сессию администратор не теряет
		}
		_, err := repo.RevokeUserSessions(ctx, tx, id, except,
			repo.Revocation{By: &p.UserID, Reason: repo.RevokePasswordChange, Now: now})
		return err
	})
	return generated, err
}

// ensureStaff — в разделе пользователей меняются только сотрудники организатора;
// тестируемые и представители клиента — через клиентов.
func ensureStaff(u repo.User) error {
	for _, r := range u.Roles {
		if !r.IsStaff() {
			return apierr.ErrNotStaffUser
		}
	}
	return nil
}
