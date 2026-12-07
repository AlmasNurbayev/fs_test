package service

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// MaxGenerate — сколько сотрудников создаётся за один запрос автогенерации (FR-CL-7):
// на каждого считается хеш пароля argon2.
const MaxGenerate = 200

// Examinees — сотрудники клиентов (FR-CL-4, FR-CL-7, FR-CL-8). Ведут администратор
// и менеджер в пределах своих клиентов (FR-ROLE-2).
type Examinees struct {
	auth *Auth
}

// NewExaminees создаёт сервис сотрудников.
func NewExaminees(a *Auth) *Examinees { return &Examinees{auth: a} }

// clientAccess — право вести сотрудников клиента; чужой клиент — «не найден» (IDOR).
func clientAccess(p *auth.Principal, clientID int64) error {
	if !p.Can(auth.PermClientsManage) {
		return apierr.ErrForbidden
	}
	if !p.CanSeeClient(clientID) {
		return apierr.ErrNotFound
	}
	return nil
}

// get — сотрудник, если он в области видимости пользователя.
func (s *Examinees) get(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Examinee, error) {
	if !p.Can(auth.PermClientsManage) {
		return repo.Examinee{}, apierr.ErrForbidden
	}
	x, err := repo.GetExaminee(ctx, q, id)
	if err != nil {
		return x, notFound(err)
	}
	if !p.CanSeeClient(x.ClientID) {
		return repo.Examinee{}, apierr.ErrNotFound
	}
	return x, nil
}

// List — страница сотрудников клиента.
func (s *Examinees) List(ctx context.Context, p *auth.Principal, f repo.ExamineeFilter) ([]repo.Examinee, int, error) {
	if err := clientAccess(p, f.ClientID); err != nil {
		return nil, 0, err
	}
	if _, err := repo.GetClient(ctx, s.auth.pool, f.ClientID); err != nil {
		return nil, 0, notFound(err)
	}
	f.Query = strings.TrimSpace(f.Query)
	return repo.ListExaminees(ctx, s.auth.pool, f)
}

// ListAll — страница сотрудников всех клиентов в области видимости пользователя.
func (s *Examinees) ListAll(ctx context.Context, p *auth.Principal, f repo.ExamineeFilter) ([]repo.Examinee, int, error) {
	if !p.Can(auth.PermClientsManage) {
		return nil, 0, apierr.ErrForbidden
	}
	f.ClientID = 0
	f.All, f.IDs = p.ClientScope()
	f.Query = strings.TrimSpace(f.Query)
	return repo.ListExaminees(ctx, s.auth.pool, f)
}

// GenerateInput — список людей и общие должность и подразделение (FR-CL-7).
type GenerateInput struct {
	People     []NewPerson
	Position   *string
	Department *string
}

// Generated — созданный сотрудник и его пароль, который показывается один раз.
type Generated struct {
	Examinee repo.Examinee
	Password string
}

// Generate создаёт сотрудников клиента по списку: логины — транслитерацией ФИО
// с числовым суффиксом при совпадении, пароли — случайные (FR-CL-7). В базе — только хеши.
// Пароль, выданный менеджером, сотрудник не обязан менять: в интерфейсе тестируемого
// смены пароля нет (решение 66).
//
// Защита от дублей при повторной загрузке (решение 70): если табельный номер уже у
// сотрудника клиента или повторяется в списке, либо ФИО совпадает без подтверждения
// AllowNameMatch, не создаётся никто — возвращается ErrExamineeDuplicates со списком строк.
func (s *Examinees) Generate(ctx context.Context, p *auth.Principal, clientID int64, in GenerateInput) ([]Generated, error) {
	if err := clientAccess(p, clientID); err != nil {
		return nil, err
	}
	errs := map[string]string{}
	switch {
	case len(in.People) == 0:
		errs["people"] = "required"
	case len(in.People) > MaxGenerate:
		errs["people"] = "too_many"
	}
	people := make([]NewPerson, len(in.People))
	for i, r := range in.People {
		r.FullName = requiredText(errs, "people", strings.Join(strings.Fields(r.FullName), " "), 200)
		r.PersonnelNo = optionalText(errs, "people", r.PersonnelNo, 50)
		people[i] = r
	}
	in.Position = optionalText(errs, "position", in.Position, 200)
	in.Department = optionalText(errs, "department", in.Department, 200)
	if len(errs) > 0 {
		return nil, apierr.FieldErrors(errs)
	}
	if _, err := repo.GetClient(ctx, s.auth.pool, clientID); err != nil {
		return nil, notFound(err)
	}
	// Предварительная проверка — до дорогих хешей паролей; окончательная — в транзакции.
	if err := checkDuplicates(ctx, s.auth.pool, clientID, people); err != nil {
		return nil, err
	}
	names := make([]string, len(people))
	for i, r := range people {
		names[i] = r.FullName
	}
	policy, err := s.auth.settings.Policy(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]Generated, len(names))
	hashes := make([]string, len(names))
	for i := range names {
		if out[i].Password, err = auth.GeneratePassword(policy.GeneratedPasswordLength); err != nil {
			return nil, err
		}
		if hashes[i], err = s.auth.hash(ctx, out[i].Password); err != nil {
			return nil, err
		}
	}
	now := s.auth.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		// Блокировка строки клиента упорядочивает параллельные загрузки одного клиента:
		// вторая увидит сотрудников, созданных первой.
		// У клиента в архиве новых сотрудников не заводят: их вход заблокирован (решение 67, FR-ARC-1).
		if err := lockActiveClient(ctx, tx, clientID); err != nil {
			return err
		}
		if err := checkDuplicates(ctx, tx, clientID, people); err != nil {
			return err
		}
		bases := make([]string, len(names))
		for i, n := range names {
			bases[i] = auth.LoginBase(n)
		}
		taken, err := repo.TakenLogins(ctx, tx, bases)
		if err != nil {
			return err
		}
		for i, n := range names {
			login := auth.UniqueLogin(bases[i], taken)
			taken[strings.ToLower(login)] = true
			userID, err := repo.CreateUser(ctx, tx, repo.NewUser{Login: login, FullName: n, PasswordHash: hashes[i]})
			if err != nil {
				return err
			}
			if err := repo.SetRoles(ctx, tx, userID, []auth.Role{auth.RoleExaminee}); err != nil {
				return err
			}
			id, err := repo.CreateExaminee(ctx, tx, repo.NewExaminee{
				ClientID: clientID, UserID: userID, FullName: n, PersonnelNo: people[i].PersonnelNo,
			})
			if err != nil {
				return err
			}
			if in.Position != nil || in.Department != nil {
				if err := repo.AddJobRecord(ctx, tx, id, in.Position, in.Department, today, p.UserID, now); err != nil {
					return err
				}
			}
			if out[i].Examinee, err = repo.GetExaminee(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// checkDuplicates ищет совпадения списка с сотрудниками клиента (решение 70).
func checkDuplicates(ctx context.Context, q db.DBTX, clientID int64, people []NewPerson) error {
	existing, err := repo.ClientExaminees(ctx, q, clientID)
	if err != nil {
		return err
	}
	if dups := FindDuplicates(people, existing); len(dups) > 0 {
		return apierr.ErrExamineeDuplicates.WithDetails(duplicatesDetails(dups))
	}
	return nil
}

// Get — сотрудник и история его должностей.
func (s *Examinees) Get(ctx context.Context, p *auth.Principal, id int64) (repo.Examinee, []repo.JobRecord, error) {
	x, err := s.get(ctx, s.auth.pool, p, id)
	if err != nil {
		return x, nil, err
	}
	h, err := repo.JobHistory(ctx, s.auth.pool, id)
	return x, h, err
}

// ExamineeInput — изменяемые поля сотрудника.
type ExamineeInput struct {
	FullName    string
	Email       *string
	PersonnelNo *string
	IsActive    bool
}

// Update меняет сотрудника; блокировка отзывает все его сессии (FR-AU-7).
func (s *Examinees) Update(ctx context.Context, p *auth.Principal, id int64, in ExamineeInput) (repo.Examinee, error) {
	errs := map[string]string{}
	in.FullName = requiredText(errs, "full_name", strings.Join(strings.Fields(in.FullName), " "), 200)
	in.Email = optionalEmail(errs, "email", in.Email)
	in.PersonnelNo = optionalText(errs, "personnel_no", in.PersonnelNo, 50)
	if len(errs) > 0 {
		return repo.Examinee{}, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	var x repo.Examinee
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		cur, err := s.get(ctx, tx, p, id)
		if err != nil {
			return err
		}
		// Разблокировать сотрудника можно, только пока клиент активен (решение 67, FR-ARC-1);
		// блокировка строки клиента упорядочивает это с архивацией клиента.
		if !cur.IsActive && in.IsActive {
			if err := lockActiveClient(ctx, tx, cur.ClientID); err != nil {
				return err
			}
		}
		// Табельный номер уникален у клиента (решение 70); гонку закрывает индекс БД.
		if in.PersonnelNo != nil {
			taken, err := repo.PersonnelNoTaken(ctx, tx, cur.ClientID, *in.PersonnelNo, id)
			if err != nil {
				return err
			}
			if taken {
				return apierr.FieldErrors(map[string]string{"personnel_no": "taken"})
			}
		}
		upd := cur
		upd.FullName, upd.Email, upd.PersonnelNo, upd.IsActive = in.FullName, in.Email, in.PersonnelNo, in.IsActive
		if err := repo.UpdateExaminee(ctx, tx, upd, now); err != nil {
			return err
		}
		if cur.IsActive && !in.IsActive {
			if _, err := repo.RevokeUserSessions(ctx, tx, cur.UserID, 0,
				repo.Revocation{By: &p.UserID, Reason: repo.RevokeUserBlocked, Now: now}); err != nil {
				return err
			}
		}
		x, err = repo.GetExaminee(ctx, tx, id)
		return err
	})
	return x, err
}

// JobInput — новая запись истории должностей (FR-CL-8).
type JobInput struct {
	Position   *string
	Department *string
	ValidFrom  *time.Time // nil — сегодня
}

// AddJob добавляет запись истории; записи не редактируются, ошибку исправляют новой записью.
func (s *Examinees) AddJob(ctx context.Context, p *auth.Principal, id int64, in JobInput) (repo.Examinee, []repo.JobRecord, error) {
	errs := map[string]string{}
	in.Position = optionalText(errs, "position", in.Position, 200)
	in.Department = optionalText(errs, "department", in.Department, 200)
	if in.Position == nil && in.Department == nil {
		errs["position"] = "required"
	}
	if len(errs) > 0 {
		return repo.Examinee{}, nil, apierr.FieldErrors(errs)
	}
	now := s.auth.now()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if in.ValidFrom != nil {
		from = *in.ValidFrom
	}
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if _, err := s.get(ctx, tx, p, id); err != nil {
			return err
		}
		return repo.AddJobRecord(ctx, tx, id, in.Position, in.Department, from, p.UserID, now)
	})
	if err != nil {
		return repo.Examinee{}, nil, err
	}
	return s.Get(ctx, p, id)
}

// ResetPassword выдаёт сотруднику новый случайный пароль и отзывает его сессии.
func (s *Examinees) ResetPassword(ctx context.Context, p *auth.Principal, id int64) (string, error) {
	x, err := s.get(ctx, s.auth.pool, p, id)
	if err != nil {
		return "", err
	}
	policy, err := s.auth.settings.Policy(ctx)
	if err != nil {
		return "", err
	}
	password, err := auth.GeneratePassword(policy.GeneratedPasswordLength)
	if err != nil {
		return "", err
	}
	hash, err := s.auth.hash(ctx, password)
	if err != nil {
		return "", err
	}
	now := s.auth.now()
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.SetPasswordHash(ctx, tx, x.UserID, hash, false, now); err != nil {
			return err
		}
		_, err := repo.RevokeUserSessions(ctx, tx, x.UserID, 0,
			repo.Revocation{By: &p.UserID, Reason: repo.RevokePasswordChange, Now: now})
		return err
	})
	return password, err
}
