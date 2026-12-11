package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Пределы реквизитов организатора (FR-RE-7): название — одна строка в шапке PDF, реквизиты —
// блок в протоколах и сертификатах.
const (
	organizerNameMax       = 300
	organizerRequisitesMax = 2000
	organizerLinesMax      = 15
)

// logoMimes — логотип только PNG или JPEG (FR-RE-7): их встраивает Typst.
var logoMimes = map[string]bool{"image/png": true, "image/jpeg": true}

// Organizer — реквизиты и логотип организатора в настройках (FR-RE-7). Меняет только
// администратор (settings.manage).
type Organizer struct {
	auth  *Auth
	blobs BlobStore
	docs  *Documents
}

// NewOrganizer создаёт сервис реквизитов.
func NewOrganizer(a *Auth, blobs BlobStore, docs *Documents) *Organizer {
	return &Organizer{auth: a, blobs: blobs, docs: docs}
}

// OrganizerInfo — реквизиты и сведения о логотипе.
type OrganizerInfo struct {
	Name       string
	Requisites string
	Logo       *repo.Image
}

func (s *Organizer) allow(p *auth.Principal) error {
	if !p.Can(auth.PermSettingsManage) {
		return apierr.ErrForbidden
	}
	return nil
}

func (s *Organizer) load(ctx context.Context, q db.DBTX, forUpdate bool) (OrganizerData, error) {
	var d OrganizerData
	err := repo.GetSetting(ctx, q, repo.OrganizerKey, &d, forUpdate)
	if errors.Is(err, repo.ErrNotFound) {
		return OrganizerData{}, nil
	}
	return d, err
}

// LogoLimit — предел размера файла логотипа (тот же, что у картинок, FR-IMG-3).
func (s *Organizer) LogoLimit(ctx context.Context, p *auth.Principal) (int, error) {
	if err := s.allow(p); err != nil {
		return 0, err
	}
	limits, err := s.auth.settings.ImageLimits(ctx)
	return limits.MaxBytes, err
}

// Get — реквизиты и логотип.
func (s *Organizer) Get(ctx context.Context, p *auth.Principal) (OrganizerInfo, error) {
	if err := s.allow(p); err != nil {
		return OrganizerInfo{}, err
	}
	d, err := s.load(ctx, s.auth.pool, false)
	if err != nil {
		return OrganizerInfo{}, err
	}
	info := OrganizerInfo{Name: d.Name, Requisites: d.Requisites}
	if d.LogoImageID != nil {
		img, err := repo.GetImage(ctx, s.auth.pool, *d.LogoImageID)
		switch {
		case err == nil:
			info.Logo = &img
		case !errors.Is(err, repo.ErrNotFound):
			return info, err
		}
	}
	return info, nil
}

// validateOrganizer — пределы длины; переводы строк в реквизитах приводятся к \n.
func validateOrganizer(name, requisites string) (string, string, error) {
	name = strings.TrimSpace(name)
	requisites = strings.TrimSpace(strings.ReplaceAll(requisites, "\r\n", "\n"))
	fields := map[string]string{}
	if strings.ContainsAny(name, "\r\n") {
		fields["name"] = "invalid"
	} else if utf8.RuneCountInString(name) > organizerNameMax {
		fields["name"] = "too_long"
	}
	if utf8.RuneCountInString(requisites) > organizerRequisitesMax || strings.Count(requisites, "\n") >= organizerLinesMax {
		fields["requisites"] = "too_long"
	}
	if len(fields) > 0 {
		return "", "", apierr.FieldErrors(fields)
	}
	return name, requisites, nil
}

// Update меняет название и реквизиты; логотип не трогает.
func (s *Organizer) Update(ctx context.Context, p *auth.Principal, name, requisites string) (OrganizerInfo, error) {
	if err := s.allow(p); err != nil {
		return OrganizerInfo{}, err
	}
	name, requisites, err := validateOrganizer(name, requisites)
	if err != nil {
		return OrganizerInfo{}, err
	}
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		d, err := s.load(ctx, tx, true)
		if err != nil {
			return err
		}
		before := map[string]any{"name": d.Name, "requisites": d.Requisites}
		d.Name, d.Requisites = name, requisites
		if err := repo.PutSetting(ctx, tx, repo.OrganizerKey, d, p.UserID, s.auth.now()); err != nil {
			return err
		}
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{
			UserID: p.UserID, Action: "update", Entity: "settings.organizer",
			Diff: map[string]any{"before": before, "after": map[string]any{"name": name, "requisites": requisites}},
		})
	})
	if err != nil {
		return OrganizerInfo{}, err
	}
	return s.Get(ctx, p)
}

// SetLogo сохраняет логотип (PNG или JPEG в пределах размера картинок, FR-IMG-3) и убирает
// прежний, если он больше нигде не используется.
func (s *Organizer) SetLogo(ctx context.Context, p *auth.Principal, data []byte) (OrganizerInfo, error) {
	if err := s.allow(p); err != nil {
		return OrganizerInfo{}, err
	}
	limits, err := s.auth.settings.ImageLimits(ctx)
	if err != nil {
		return OrganizerInfo{}, err
	}
	img, code := inspectImage(limits, data)
	switch {
	case code == imageTooLarge:
		return OrganizerInfo{}, fileLimit(code, "max_bytes", limits.MaxBytes)
	case code == imageSideTooLarge:
		return OrganizerInfo{}, fileLimit(code, "max_side", limits.MaxSide)
	case code != "" || !logoMimes[img.Mime]:
		return OrganizerInfo{}, apierr.FieldErrors(map[string]string{"file": "logo_format"})
	}
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		d, err := s.load(ctx, tx, true)
		if err != nil {
			return err
		}
		// Логотип — картинка библиотеки организатора; тот же файл уже может быть у вопроса.
		img, _, err = storeImage(ctx, tx, s.blobs, img, data, p.UserID)
		if err != nil {
			return err
		}
		old := d.LogoImageID
		d.LogoImageID = &img.ID
		if err := repo.PutSetting(ctx, tx, repo.OrganizerKey, d, p.UserID, s.auth.now()); err != nil {
			return err
		}
		if old != nil && *old != img.ID {
			if err := repo.DeleteOrphanImages(ctx, tx, []int64{*old}); err != nil {
				return err
			}
		}
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{
			UserID: p.UserID, Action: "update", Entity: "settings.organizer",
			Diff: map[string]any{"logo_image_id": map[string]any{"before": old, "after": img.ID}},
		})
	})
	if err != nil {
		return OrganizerInfo{}, err
	}
	return s.Get(ctx, p)
}

// DeleteLogo убирает логотип: PDF выводятся без него (FR-RE-2).
func (s *Organizer) DeleteLogo(ctx context.Context, p *auth.Principal) (OrganizerInfo, error) {
	if err := s.allow(p); err != nil {
		return OrganizerInfo{}, err
	}
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		d, err := s.load(ctx, tx, true)
		if err != nil || d.LogoImageID == nil {
			return err
		}
		old := *d.LogoImageID
		d.LogoImageID = nil
		if err := repo.PutSetting(ctx, tx, repo.OrganizerKey, d, p.UserID, s.auth.now()); err != nil {
			return err
		}
		if err := repo.DeleteOrphanImages(ctx, tx, []int64{old}); err != nil {
			return err
		}
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{
			UserID: p.UserID, Action: "update", Entity: "settings.organizer",
			Diff: map[string]any{"logo_image_id": map[string]any{"before": old, "after": nil}},
		})
	})
	if err != nil {
		return OrganizerInfo{}, err
	}
	return s.Get(ctx, p)
}

// Logo — содержимое логотипа для просмотра в настройках.
//
// Логотип — любому сотруднику, не только администратору: он стоит в шапке админки и в каждом
// PDF, секрета в нём нет. Тестируемому — нет: его интерфейсу логотип не нужен.
func (s *Organizer) Logo(ctx context.Context, p *auth.Principal) (repo.Image, []byte, error) {
	if p == nil || len(p.Roles) == 0 || p.Has(auth.RoleExaminee) {
		return repo.Image{}, nil, apierr.ErrForbidden
	}
	d, err := s.load(ctx, s.auth.pool, false)
	if err != nil {
		return repo.Image{}, nil, err
	}
	if d.LogoImageID == nil {
		return repo.Image{}, nil, apierr.ErrNotFound
	}
	img, err := repo.GetImage(ctx, s.auth.pool, *d.LogoImageID)
	if err != nil {
		return repo.Image{}, nil, notFound(err)
	}
	data, err := s.blobs.Get(ctx, s.auth.pool, img.ID)
	return img, data, notFound(err)
}

// Sample — образец PDF с текущими логотипом и реквизитами: проверить, как выглядит шапка.
func (s *Organizer) Sample(ctx context.Context, p *auth.Principal) ([]byte, error) {
	info, err := s.Get(ctx, p)
	if err != nil {
		return nil, err
	}
	var requisites any
	if info.Requisites != "" {
		requisites = info.Requisites
	}
	body := map[string]any{
		"requisites": requisites,
		"rows": [][]any{
			{"Иванов Иван Иванович", "Бухгалтерия", "8 из 10", "80 %", map[string]string{"t": "сдал", "tone": "ok"}},
			{"Әбенова Гүлнұр Қайратқызы", "Кадры", "4 из 10", "40 %", map[string]string{"t": "Аннулирован", "tone": "annulled"}},
			{"Петров Пётр", "Расчётный отдел", "3 из 10", "30 %", map[string]string{"t": "не сдал", "tone": "bad"}},
		},
		"annulled": []int{1},
	}
	page := DocPage{Title: "Образец оформления PDF", Meta: [][2]string{{"Клиент", "Пример клиента"}, {"Период", "01.12.2026 — 31.12.2026"}}}
	return s.docs.PDF(ctx, p, "sample", page, body)
}
