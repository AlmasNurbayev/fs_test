package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Сертификаты (FR-RE-6, решение 130).
const (
	ReportCertificate  = "certificate"
	ReportCertificates = "certificates"

	// CertificateFormatKey — настройка формата номера сертификата.
	CertificateFormatKey = "certificate_number_format"
	// DefaultCertificateFormat — формат номера, если настройка не задана: 2026-000123.
	DefaultCertificateFormat = "{year}-{seq:06}"
	certificateFormatMax     = 40

	// revokedText — пометка недействительного сертификата.
	revokedText = "Сертификат недействителен: результат аннулирован"
)

// formatToken — подстановки формата: {year} и {seq} или {seq:0N} (ширина с нулями, N от 1 до 9).
var formatToken = regexp.MustCompile(`\{year\}|\{seq(?::0([1-9]))?\}`)

// formatLiteral — текст между подстановками: буквы, цифры, пробел, точка, дефис, подчёркивание,
// №, #. Косой черты нет: номер входит в имя файла.
var formatLiteral = regexp.MustCompile(`^[\p{L}0-9 ._\-№#]*$`)

// validateCertificateFormat — формат с одной {year} и одной {seq}: счётчик ведётся по годам,
// поэтому номер без года повторился бы через год.
func validateCertificateFormat(f string) (string, error) {
	f = strings.TrimSpace(f)
	bad := apierr.FieldErrors(map[string]string{"number_format": "invalid"})
	if f == "" || utf8.RuneCountInString(f) > certificateFormatMax {
		return "", bad
	}
	years, seqs := 0, 0
	for _, m := range formatToken.FindAllString(f, -1) {
		if m == "{year}" {
			years++
		} else {
			seqs++
		}
	}
	if years != 1 || seqs != 1 || !formatLiteral.MatchString(formatToken.ReplaceAllString(f, "")) {
		return "", bad
	}
	return f, nil
}

// formatCertificateNumber подставляет год и порядковый номер.
func formatCertificateNumber(f string, year int, seq int64) string {
	return formatToken.ReplaceAllStringFunc(f, func(m string) string {
		if m == "{year}" {
			return strconv.Itoa(year)
		}
		if w := formatToken.FindStringSubmatch(m)[1]; w != "" {
			return fmt.Sprintf("%0"+w+"d", seq)
		}
		return strconv.FormatInt(seq, 10)
	})
}

// certificateFormat — формат номера из настроек; неверный или пустой — по умолчанию.
func certificateFormat(ctx context.Context, q db.DBTX) (string, error) {
	var f string
	err := repo.GetSetting(ctx, q, CertificateFormatKey, &f, false)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return "", err
	}
	if f, err = validateCertificateFormat(f); err != nil {
		return DefaultCertificateFormat, nil
	}
	return f, nil
}

// issueCertificates выдаёт сертификаты, которые положены назначениям assignmentIDs или всем
// назначениям тестирования testID (решение 130): первой сдавшей и не аннулированной попытке,
// если у назначения нет действующего сертификата и в тестировании включена выдача. Номера —
// по порядку завершения попыток, год номера — год выдачи в поясе по умолчанию. Возвращает
// число выданных.
func issueCertificates(ctx context.Context, tx pgx.Tx, assignmentIDs []int64, testID int64, now time.Time) (int, error) {
	// Сначала без блокировки: обычно выдавать нечего, и завершения попыток не ждут друг друга.
	list, err := repo.CertificateCandidates(ctx, tx, assignmentIDs, testID)
	if err != nil || len(list) == 0 {
		return 0, err
	}
	format, err := certificateFormat(ctx, tx)
	if err != nil {
		return 0, err
	}
	var zone string
	if err := repo.GetSetting(ctx, tx, "default_time_zone", &zone, false); err != nil && !errors.Is(err, repo.ErrNotFound) {
		return 0, err
	}
	loc, ok := loadZone(zone)
	if !ok {
		loc, _ = loadZone(defaultTimeZone)
	}
	year := now.In(loc).Year()
	if err := repo.LockCertificateCounter(ctx, tx, year); err != nil {
		return 0, err
	}
	// Под блокировкой — заново: параллельная выдача могла успеть раньше.
	if list, err = repo.CertificateCandidates(ctx, tx, assignmentIDs, testID); err != nil || len(list) == 0 {
		return 0, err
	}
	first, err := repo.ReserveCertificateNumbers(ctx, tx, year, len(list))
	if err != nil {
		return 0, err
	}
	for i, c := range list {
		if err := repo.InsertCertificate(ctx, tx, c.AttemptID, formatCertificateNumber(format, year, first+int64(i)), now); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// CertificateFormatInfo — формат номера и пример следующего номера.
type CertificateFormatInfo struct {
	Format  string
	Example string
}

// CertificateSettings — формат номера сертификата (FR-RE-6): только администратор.
func (s *Organizer) CertificateSettings(ctx context.Context, p *auth.Principal) (CertificateFormatInfo, error) {
	if err := s.allow(p); err != nil {
		return CertificateFormatInfo{}, err
	}
	f, err := certificateFormat(ctx, s.auth.pool)
	if err != nil {
		return CertificateFormatInfo{}, err
	}
	return CertificateFormatInfo{Format: f, Example: formatCertificateNumber(f, s.auth.now().Year(), 123)}, nil
}

// SetCertificateFormat меняет формат номера: действует на новые номера, выданные не меняются.
func (s *Organizer) SetCertificateFormat(ctx context.Context, p *auth.Principal, format string) (CertificateFormatInfo, error) {
	if err := s.allow(p); err != nil {
		return CertificateFormatInfo{}, err
	}
	format, err := validateCertificateFormat(format)
	if err != nil {
		return CertificateFormatInfo{}, err
	}
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		var before string
		if err := repo.GetSetting(ctx, tx, CertificateFormatKey, &before, true); err != nil && !errors.Is(err, repo.ErrNotFound) {
			return err
		}
		if err := repo.PutSetting(ctx, tx, CertificateFormatKey, format, p.UserID, s.auth.now()); err != nil {
			return err
		}
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{
			UserID: p.UserID, Action: "update", Entity: "settings.certificate_number_format",
			Diff: map[string]any{"before": before, "after": format},
		})
	})
	if err != nil {
		return CertificateFormatInfo{}, err
	}
	return s.CertificateSettings(ctx, p)
}

// SetCertificates включает или выключает выдачу сертификатов — и у назначенного тестирования:
// на вопросы, отбор и баллы она не влияет (решение 130). При включении сертификаты сразу
// получают те, кто уже сдал; выключение новых не выдаёт, выданные остаются действительными.
// Возвращает карточку и число выданных сейчас сертификатов.
func (s *Tests) SetCertificates(ctx context.Context, p *auth.Principal, id int64, on bool) (TestCard, int, error) {
	if err := s.allow(p); err != nil {
		return TestCard{}, 0, err
	}
	if _, err := visibleTest(ctx, s.auth.pool, p, id); err != nil {
		return TestCard{}, 0, err
	}
	now := s.auth.now()
	var out TestCard
	issued := 0
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockTest(ctx, tx, id); err != nil {
			return notFound(err)
		}
		cur, err := visibleTest(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if cur.Status == TestArchived {
			return apierr.ErrTestArchived
		}
		if cur.IssueCertificate != on {
			if err := repo.SetTestCertificates(ctx, tx, id, on, now); err != nil {
				return err
			}
			if err := repo.WriteAudit(ctx, tx, repo.AuditEntry{
				UserID: p.UserID, Action: "update", Entity: "test", EntityID: id,
				Diff: map[string]any{"before": map[string]any{"issue_certificate": cur.IssueCertificate},
					"after": map[string]any{"issue_certificate": on}},
			}); err != nil {
				return err
			}
		}
		if on {
			if issued, err = issueCertificates(ctx, tx, nil, id, now); err != nil {
				return err
			}
		}
		t, err := repo.GetTest(ctx, tx, id)
		if err != nil {
			return err
		}
		out, err = s.card(ctx, tx, t)
		return err
	})
	return out, issued, err
}

// Certificates — реестр сертификатов в области видимости пользователя (FR-RE-6).
func (s *Reports) Certificates(ctx context.Context, p *auth.Principal, m ClientMeta, f repo.CertificateFilter) ([]repo.CertificateRow, int, error) {
	if !p.Can(auth.PermCertificate) {
		return nil, 0, apierr.ErrForbidden
	}
	f.All, f.IDs = p.ClientScope()
	list, total, err := repo.ListCertificates(ctx, s.auth.pool, f)
	if err != nil {
		return nil, 0, err
	}
	params := map[string]any{}
	for name, id := range map[string]int64{"client_id": f.ClientID, "project_id": f.ProjectID, "test_id": f.TestID} {
		if id != 0 {
			params[name] = id
		}
	}
	if f.Query != "" {
		params["q"] = f.Query
	}
	if f.Status != "" {
		params["status"] = f.Status
	}
	return list, total, s.log(ctx, p, m, ReportCertificates, params)
}

// CertificatePDF — сертификат в PDF для сотрудников организатора и представителя клиента;
// чужой клиент — 404.
func (s *Reports) CertificatePDF(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) (ReportFile, error) {
	if !p.Can(auth.PermCertificate) {
		return ReportFile{}, apierr.ErrForbidden
	}
	c, err := repo.GetCertificate(ctx, s.auth.pool, id)
	if err != nil {
		return ReportFile{}, notFound(err)
	}
	if !p.CanSeeClient(c.Attempt.ClientID) {
		return ReportFile{}, apierr.ErrNotFound
	}
	return s.certificateFile(ctx, p, m, c)
}

// MyCertificatePDF — свой действующий сертификат тестируемого, если результат ему показывается.
func (s *Reports) MyCertificatePDF(ctx context.Context, p *auth.Principal, m ClientMeta, id int64) (ReportFile, error) {
	list, err := s.myResultsData(ctx, p)
	if err != nil {
		return ReportFile{}, err
	}
	for _, r := range list {
		if r.CertificateID != nil && *r.CertificateID == id {
			c, err := repo.GetCertificate(ctx, s.auth.pool, id)
			if err != nil {
				return ReportFile{}, notFound(err)
			}
			return s.certificateFile(ctx, p, m, c)
		}
	}
	return ReportFile{}, apierr.ErrNotFound
}

func (s *Reports) certificateFile(ctx context.Context, p *auth.Principal, m ClientMeta, c repo.CertificateRow) (ReportFile, error) {
	t, err := repo.GetTest(ctx, s.auth.pool, c.Attempt.TestID)
	if err != nil {
		return ReportFile{}, err
	}
	loc := s.docs.Stamp(ctx, p).Loc
	a := c.Attempt
	version := ""
	if t.Version != nil && t.SoftwareShortName != nil {
		version = *t.SoftwareShortName + " " + VersionLabel(t.Version.Major, t.Version.Minor, t.Version.Release)
	}
	job := []string{}
	for _, v := range []*string{a.Position, a.Department} {
		if v != nil && strings.TrimSpace(*v) != "" {
			job = append(job, strings.TrimSpace(*v))
		}
	}
	finished := "—"
	if a.FinishedAt != nil {
		finished = a.FinishedAt.In(loc).Format("02.01.2006")
	}
	body := map[string]any{
		"number":    c.Number,
		"full_name": a.FullName,
		"job":       strings.Join(job, ", "),
		"client":    a.ClientName,
		"test":      nameOf(a.TestName, a.TestNameKK),
		"version":   version,
		"date":      finished,
		"result":    scoreText(a.Score, a.MaxScore, a.Percent),
		"issued":    c.IssuedAt.In(loc).Format("02.01.2006"),
		"revoked":   c.RevokedAt != nil,
	}
	page := DocPage{Title: "Сертификат", Landscape: true, Requisites: true}
	if c.RevokedAt != nil {
		page.Warning = revokedText
	}
	data, err := s.docs.PDF(ctx, p, "certificate", page, body)
	if err != nil {
		return ReportFile{}, err
	}
	if err := s.logAs(ctx, p, m, ReportCertificate, map[string]any{"certificate_id": c.ID, "number": c.Number}, "pdf"); err != nil {
		return ReportFile{}, err
	}
	return ReportFile{Name: fileName("Сертификат "+c.Number+" — "+a.FullName, "pdf"), ContentType: contentPDF, Data: data}, nil
}
