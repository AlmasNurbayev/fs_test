package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/importer"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Действия над строкой файла в предпросмотре (FR-IMP-3).
const (
	ImportCreate = "create"
	ImportUpdate = "update"
	ImportSkip   = "skip"
)

// Коды проблем строки, которые находит сервис по справочникам и базе (FR-IMP-4); коды разбора
// и содержимого вопроса — в пакете importer и import_rules.go.
const (
	problemVersionUnknown    = "version_unknown"
	problemVersionArchived   = "version_archived"
	problemVersionNoSoftware = "version_no_software"
	problemVersionRange      = "version_range"
	problemIDNotFound        = "id_not_found"
	problemIDOtherOwner      = "id_other_owner"
	problemIDOtherTopic      = "id_other_topic"
	problemIDOtherSoftware   = "id_other_software"
	problemIDSkipped         = "id_skipped"
	problemQuestionUsed      = "question_used"
	problemImagePrefix       = "image_"
	// previewTTL — сколько живёт предпросмотр, который не загрузили: потом файл удаляется.
	previewTTL = 24 * time.Hour
)

// ImportForm — параметры формы загрузки (FR-IMP-1, разд. 5.3).
type ImportForm struct {
	Mode          string
	OwnerClientID *int64 // nil — библиотека организатора
	TopicID       int64
	SoftwareID    *int64
	VersionFromID *int64
	VersionToID   *int64
}

// Imports — импорт вопросов из XLSX и ZIP (FR-IMP-1…8). Доступен тем, кто ведёт банк вопросов
// (questions.manage), в пределах области видимости (FR-ROLE-2).
type Imports struct {
	auth   *Auth
	images *Images
	dir    string // каталог временных файлов (TEMP_DIR)
	log    *slog.Logger
}

// NewImports создаёт сервис импорта; исходные файлы лежат в dir/imports.
func NewImports(a *Auth, images *Images, dir string, log *slog.Logger) *Imports {
	return &Imports{auth: a, images: images, dir: filepath.Join(dir, "imports"), log: log}
}

func (s *Imports) allow(p *auth.Principal) error {
	if !p.Can(auth.PermQuestionsManage) {
		return apierr.ErrForbidden
	}
	return nil
}

// AllowTemplate — право скачать шаблон файла.
func (s *Imports) AllowTemplate(p *auth.Principal) error { return s.allow(p) }

// ImportRow — строка предпросмотра: что с ней будет и что в ней не так.
type ImportRow struct {
	Line         int
	Action       string
	QuestionID   *int64 // у обновляемой строки
	Text         string
	OptionsCount int
	Type         string
	Problems     []importer.Problem

	input      QuestionInput // для сохранения; ImageIDs заполняются при сохранении
	imageNames []string
}

// HasErrors — есть ли у строки ошибки (предупреждения не в счёт).
func (r ImportRow) HasErrors() bool {
	return slices.ContainsFunc(r.Problems, func(p importer.Problem) bool { return !p.Warning })
}

// ImportSummary — итог предпросмотра: «будет создано N, обновлено M, пропущено K» (FR-IMP-3).
type ImportSummary struct {
	Create, Update, Skip, Errors, Warnings int
}

// ImportPreview — запись импорта и разбор файла.
type ImportPreview struct {
	Import       repo.Import
	Rows         []ImportRow
	FileProblems []importer.Problem // проблемы всего файла (строка 1: нераспознанные колонки)
	Summary      ImportSummary
}

// importFileError переводит ошибку файла в ответ API.
func importFileError(err error) error {
	var fe *importer.FileError
	if errors.As(err, &fe) {
		return apierr.ErrImportFile.WithDetails(map[string]any{"code": fe.Code})
	}
	return err
}

// checkImportForm проверяет параметры формы: режим, владелец, тема, ПО и версии. Возвращает
// тему и версии выбранного ПО.
func checkImportForm(ctx context.Context, q db.DBTX, p *auth.Principal, f ImportForm) (repo.Topic, []repo.SoftwareVersion, error) {
	if f.Mode != repo.ImportModeAdd && f.Mode != repo.ImportModeAddUpdate {
		return repo.Topic{}, nil, apierr.FieldErrors(map[string]string{"mode": "invalid"})
	}
	if f.OwnerClientID != nil {
		if !p.CanSeeClient(*f.OwnerClientID) {
			return repo.Topic{}, nil, apierr.FieldErrors(map[string]string{"owner_client_id": "invalid"})
		}
		c, err := repo.GetClient(ctx, q, *f.OwnerClientID)
		if errors.Is(err, repo.ErrNotFound) {
			return repo.Topic{}, nil, apierr.FieldErrors(map[string]string{"owner_client_id": "invalid"})
		}
		if err != nil {
			return repo.Topic{}, nil, err
		}
		if !c.IsActive {
			return repo.Topic{}, nil, apierr.ErrClientArchived
		}
	} else if !canSeeOwner(p, nil) {
		return repo.Topic{}, nil, apierr.ErrNotFound
	}
	t, err := targetTopic(ctx, q, p, f.TopicID)
	if err != nil {
		return t, nil, err
	}
	// Вопросы файла — материал владельца темы: выбранные владелец и тема должны совпадать.
	if ownerKey(t.OwnerClientID) != ownerKey(f.OwnerClientID) {
		return t, nil, apierr.FieldErrors(map[string]string{"topic_id": "foreign_owner"})
	}
	content := repo.QuestionContent{SoftwareID: f.SoftwareID, VersionFromID: f.VersionFromID, VersionToID: f.VersionToID}
	if err := checkVersions(ctx, q, content, nil); err != nil {
		return t, nil, err
	}
	var versions []repo.SoftwareVersion
	if f.SoftwareID != nil {
		if versions, err = repo.ListVersions(ctx, q, *f.SoftwareID); err != nil {
			return t, nil, err
		}
	}
	return t, versions, nil
}

func formOf(i repo.Import) ImportForm {
	return ImportForm{Mode: i.Mode, OwnerClientID: i.OwnerClientID, TopicID: i.TopicID, SoftwareID: i.SoftwareID,
		VersionFromID: i.VersionFromID, VersionToID: i.VersionToID}
}

// Upload принимает файл: сохраняет его на диск, разбирает, сверяет со справочниками и
// возвращает предпросмотр (FR-IMP-3). В базе ничего из вопросов не меняется.
func (s *Imports) Upload(ctx context.Context, p *auth.Principal, f ImportForm, name string, file io.Reader) (ImportPreview, error) {
	if err := s.allow(p); err != nil {
		return ImportPreview{}, err
	}
	if _, _, err := checkImportForm(ctx, s.auth.pool, p, f); err != nil {
		return ImportPreview{}, err
	}
	s.expirePreviews(ctx)

	path, size, sum, err := s.save(file)
	if err != nil {
		return ImportPreview{}, err
	}
	keep := false
	defer func() {
		if !keep {
			s.remove(path)
		}
	}()
	src, closeFile, err := s.openFile(path)
	if err != nil {
		return ImportPreview{}, err
	}
	defer closeFile()

	imp := repo.Import{Mode: f.Mode, OwnerClientID: f.OwnerClientID, TopicID: f.TopicID, SoftwareID: f.SoftwareID,
		VersionFromID: f.VersionFromID, VersionToID: f.VersionToID, FileName: truncateRunes(filepath.Base(name), 255),
		FilePath: &path, FileSize: size, FileSHA256: sum, UploadedBy: p.UserID}
	plan, err := s.plan(ctx, s.auth.pool, p, imp, src)
	if err != nil {
		return ImportPreview{}, err
	}
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if imp.ID, err = repo.InsertImport(ctx, tx, imp); err != nil {
			return err
		}
		return s.savePreview(ctx, tx, imp.ID, plan)
	})
	if err != nil {
		return ImportPreview{}, err
	}
	keep = true
	if plan.Import, err = repo.GetImport(ctx, s.auth.pool, imp.ID); err != nil {
		return ImportPreview{}, err
	}
	return plan, nil
}

// root открывает каталог файлов импорта. Все операции с файлами идут через него: имя из базы
// не может вывести за пределы каталога (os.Root отвергает «..» и ссылки наружу).
func (s *Imports) root() (*os.Root, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenRoot(s.dir)
}

// remove удаляет файл импорта по имени; отсутствие файла не ошибка.
func (s *Imports) remove(name string) {
	root, err := s.root()
	if err != nil {
		s.log.Warn("не удалось открыть каталог файлов импорта", "error", err)
		return
	}
	defer root.Close()
	if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Warn("не удалось удалить файл импорта", "error", err)
	}
}

// save пишет тело файла на диск с ограничением размера и считает хеш (FR-IMP-8). Возвращает
// имя файла в каталоге импорта; именно оно хранится в imports.file_path.
func (s *Imports) save(r io.Reader) (name string, size int64, sum []byte, err error) {
	root, err := s.root()
	if err != nil {
		return "", 0, nil, err
	}
	defer root.Close()
	var rnd [16]byte
	if _, err = rand.Read(rnd[:]); err != nil {
		return "", 0, nil, err
	}
	name = hex.EncodeToString(rnd[:]) + ".upload"
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, nil, err
	}
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, importer.MaxZipBytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		_ = root.Remove(name)
		return "", 0, nil, err
	case size == 0:
		_ = root.Remove(name)
		return "", 0, nil, apierr.FieldErrors(map[string]string{"file": "required"})
	case size > importer.MaxZipBytes:
		_ = root.Remove(name)
		return "", 0, nil, apierr.ErrImportFile.WithDetails(map[string]any{"code": importer.CodeTooLarge, "max_bytes": importer.MaxZipBytes})
	}
	return name, size, h.Sum(nil), nil
}

// expirePreviews закрывает давние предпросмотры и удаляет их файлы; сбой не мешает загрузке.
func (s *Imports) expirePreviews(ctx context.Context) {
	paths, err := repo.ExpirePreviews(ctx, s.auth.pool, s.auth.now().Add(-previewTTL))
	if err != nil {
		s.log.Warn("не удалось закрыть старые предпросмотры импорта", "error", err)
		return
	}
	for _, name := range paths {
		s.remove(name)
	}
}

func (s *Imports) openFile(name string) (*importer.Source, func(), error) {
	root, err := s.root()
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, apierr.ErrImportFileGone
		}
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	src, err := importer.OpenReaderAt(f, st.Size())
	if err != nil {
		_ = f.Close()
		return nil, nil, importFileError(err)
	}
	return src, func() { _ = f.Close() }, nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// savePreview записывает итог разбора в запись импорта.
func (s *Imports) savePreview(ctx context.Context, tx pgx.Tx, id int64, plan ImportPreview) error {
	report, err := json.Marshal(plan.allProblems())
	if err != nil {
		return err
	}
	return repo.SavePreview(ctx, tx, id, plan.Summary.Create, plan.Summary.Update, plan.Summary.Skip, plan.Summary.Errors, report)
}

func (pl ImportPreview) allProblems() []importer.Problem {
	out := slices.Clone(pl.FileProblems)
	for _, r := range pl.Rows {
		out = append(out, r.Problems...)
	}
	return out
}

// Get — запись импорта; у не загруженного предпросмотр строится заново по файлу.
func (s *Imports) Get(ctx context.Context, p *auth.Principal, id int64) (ImportPreview, error) {
	imp, err := s.visible(ctx, s.auth.pool, p, id)
	if err != nil {
		return ImportPreview{}, err
	}
	if imp.Status != repo.ImportPreview {
		return ImportPreview{Import: imp}, nil
	}
	if imp.FilePath == nil {
		return ImportPreview{}, apierr.ErrImportFileGone
	}
	src, closeFile, err := s.openFile(*imp.FilePath)
	if err != nil {
		return ImportPreview{}, err
	}
	defer closeFile()
	plan, err := s.plan(ctx, s.auth.pool, p, imp, src)
	if err != nil {
		return ImportPreview{}, err
	}
	plan.Import = imp
	return plan, nil
}

// visible — запись импорта, если её видит пользователь: свои импорты и все — администратору.
func (s *Imports) visible(ctx context.Context, q db.DBTX, p *auth.Principal, id int64) (repo.Import, error) {
	if err := s.allow(p); err != nil {
		return repo.Import{}, err
	}
	imp, err := repo.GetImport(ctx, q, id)
	if err != nil {
		return imp, notFound(err)
	}
	if imp.UploadedBy != p.UserID && !p.Has(auth.RoleAdmin) {
		return repo.Import{}, apierr.ErrNotFound
	}
	return imp, nil
}

// List — журнал импортов (FR-IMP-7).
func (s *Imports) List(ctx context.Context, p *auth.Principal, limit, offset int) ([]repo.Import, int, error) {
	if err := s.allow(p); err != nil {
		return nil, 0, err
	}
	f := repo.ImportFilter{Limit: limit, Offset: offset}
	if !p.Has(auth.RoleAdmin) {
		f.UploadedBy = &p.UserID
	}
	return repo.ListImports(ctx, s.auth.pool, f)
}

// Cancel отменяет несохранённый предпросмотр и удаляет файл.
func (s *Imports) Cancel(ctx context.Context, p *auth.Principal, id int64) error {
	var path *string
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockImport(ctx, tx, id); err != nil {
			return notFound(err)
		}
		imp, err := s.visible(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if imp.Status != repo.ImportPreview {
			return apierr.ErrImportNotPending
		}
		path = imp.FilePath
		_, err = tx.Exec(ctx, `UPDATE imports SET status = 'cancelled', file_path = NULL WHERE id = $1`, id)
		return err
	})
	if err == nil && path != nil {
		s.remove(*path)
	}
	return err
}

// ---------- сверка строк

// imageInfo — результат проверки картинки из архива.
type imageInfo struct {
	meta repo.Image
	code string // пусто — годится; иначе image_<код отказа>
}

// planner — состояние одного разбора: справочники, кеш картинок и загруженные вопросы.
type planner struct {
	s        *Imports
	q        db.DBTX
	p        *auth.Principal
	imp      repo.Import
	src      *importer.Source
	topic    repo.Topic
	versions map[importer.Version]repo.SoftwareVersion
	limits   ImageLimits
	images   map[string]imageInfo
}

// plan разбирает файл и сверяет каждую строку со справочниками и вопросами банка (FR-IMP-4,
// FR-IMP-5). Ничего не пишет: им пользуются и предпросмотр, и сохранение (внутри транзакции).
func (s *Imports) plan(ctx context.Context, q db.DBTX, p *auth.Principal, imp repo.Import, src *importer.Source) (ImportPreview, error) {
	topic, versions, err := checkImportForm(ctx, q, p, formOf(imp))
	if err != nil {
		return ImportPreview{}, err
	}
	limits, err := s.auth.settings.ImageLimits(ctx)
	if err != nil {
		return ImportPreview{}, err
	}
	parsed, err := importer.Parse(src)
	if err != nil {
		return ImportPreview{}, importFileError(err)
	}
	pl := &planner{s: s, q: q, p: p, imp: imp, src: src, topic: topic, limits: limits,
		versions: map[importer.Version]repo.SoftwareVersion{}, images: map[string]imageInfo{}}
	for _, v := range versions {
		pl.versions[importer.Version{Major: v.Major, Minor: v.Minor, Release: v.Release}] = v
	}

	var out ImportPreview
	byLine := map[int][]importer.Problem{}
	for _, pr := range parsed.Problems {
		if pr.Row <= 1 {
			out.FileProblems = append(out.FileProblems, pr)
			continue
		}
		byLine[pr.Row] = append(byLine[pr.Row], pr)
	}
	for _, r := range parsed.Rows {
		row, err := pl.row(ctx, r, byLine[r.Line])
		if err != nil {
			return ImportPreview{}, err
		}
		out.Rows = append(out.Rows, row)
		switch {
		case row.Action == ImportSkip:
			out.Summary.Skip++
		case row.HasErrors():
			out.Summary.Errors++
		case row.Action == ImportUpdate:
			out.Summary.Update++
		default:
			out.Summary.Create++
		}
		for _, pr := range row.Problems {
			if pr.Warning {
				out.Summary.Warnings++
			}
		}
	}
	return out, nil
}

// row сверяет одну строку; problems — найденное разбором.
func (pl *planner) row(ctx context.Context, r importer.Row, problems []importer.Problem) (ImportRow, error) {
	row := ImportRow{Line: r.Line, Action: ImportCreate, OptionsCount: len(r.Options), Type: r.Type, Text: rowText(r), imageNames: r.Images}
	problems = append(problems, CheckImportRow(r, problems)...)
	add := func(col, code, value string) {
		problems = append(problems, importer.Problem{Row: r.Line, Column: col, Code: code, Value: value})
	}

	content := importContent(r)
	content.SoftwareID = pl.imp.SoftwareID
	content.VersionFromID, content.VersionToID = pl.imp.VersionFromID, pl.imp.VersionToID
	pl.rowVersions(r, &content, add)

	// «Добавить новые»: строка с ID — уже существующий вопрос, она пропускается (FR-IMP-5).
	if r.ID != nil && pl.imp.Mode == repo.ImportModeAdd {
		row.Action = ImportSkip
		problems = append(problems, importer.Problem{Row: r.Line, Column: importer.ColID, Code: problemIDSkipped, Warning: true})
	}
	shas := pl.rowImages(r, add)
	if r.ID != nil && pl.imp.Mode == repo.ImportModeAddUpdate {
		row.Action = ImportUpdate
		row.QuestionID = r.ID
		if err := pl.checkExisting(ctx, r, content, shas, add); err != nil {
			return row, err
		}
	}
	row.Problems = problems
	row.input = QuestionInput{TopicID: pl.imp.TopicID, IsActive: r.Active, QuestionContent: content}
	return row, nil
}

func rowText(r importer.Row) string {
	switch {
	case r.Text != nil:
		return truncateRunes(*r.Text, 200)
	case r.TextKK != nil:
		return truncateRunes(*r.TextKK, 200)
	}
	return ""
}

// rowVersions задаёт диапазон версий вопроса: форма, уточнённая колонками строки (FR-IMP-1).
func (pl *planner) rowVersions(r importer.Row, c *repo.QuestionContent, add func(col, code, value string)) {
	pick := func(col string, v *importer.Version, dst **int64) (repo.SoftwareVersion, bool) {
		if v == nil {
			return repo.SoftwareVersion{}, false
		}
		if pl.imp.SoftwareID == nil {
			add(col, problemVersionNoSoftware, "")
			return repo.SoftwareVersion{}, false
		}
		found, ok := pl.versions[*v]
		switch {
		case !ok:
			add(col, problemVersionUnknown, fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Release))
			return found, false
		case !found.IsActive && !samePtr(pl.imp.VersionFromID, &found.ID) && !samePtr(pl.imp.VersionToID, &found.ID):
			add(col, problemVersionArchived, fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Release))
			return found, false
		}
		id := found.ID
		*dst = &id
		return found, true
	}
	from, fromOK := pick(importer.ColVersionFrom, r.VersionFrom, &c.VersionFromID)
	to, toOK := pick(importer.ColVersionTo, r.VersionTo, &c.VersionToID)

	// Границу, которой в строке нет, берём из формы, чтобы проверить диапазон целиком.
	if !fromOK && c.VersionFromID != nil && r.VersionFrom == nil {
		from, fromOK = pl.byID(*c.VersionFromID)
	}
	if !toOK && c.VersionToID != nil && r.VersionTo == nil {
		to, toOK = pl.byID(*c.VersionToID)
	}
	if fromOK && toOK && versionNumber(to) < versionNumber(from) {
		add(importer.ColVersionTo, problemVersionRange, "")
	}
}

func (pl *planner) byID(id int64) (repo.SoftwareVersion, bool) {
	for _, v := range pl.versions {
		if v.ID == id {
			return v, true
		}
	}
	return repo.SoftwareVersion{}, false
}

// rowImages проверяет картинки строки по содержимому и настройкам (FR-IMG-3, FR-IMG-4) и
// возвращает их хеши по порядку.
func (pl *planner) rowImages(r importer.Row, add func(col, code, value string)) [][]byte {
	var shas [][]byte
	for _, name := range r.Images {
		if !pl.src.HasImage(name) {
			continue // «картинка не найдена» уже сообщил разбор
		}
		info := pl.image(name)
		if info.code != "" {
			add(importer.ColImage, problemImagePrefix+info.code, name)
			continue
		}
		shas = append(shas, info.meta.SHA256)
	}
	return shas
}

// image читает и проверяет картинку архива один раз на весь разбор.
func (pl *planner) image(name string) imageInfo {
	key := strings.ToLower(name)
	if info, ok := pl.images[key]; ok {
		return info
	}
	var info imageInfo
	data, err := pl.src.Image(name)
	if err != nil {
		info.code = imageTooLarge
	} else {
		info.meta, info.code = inspectImage(pl.limits, data)
	}
	pl.images[key] = info
	return info
}

// checkExisting сверяет строку с обновляемым вопросом: он есть, того же владельца, темы и ПО
// и, если уже попадал в попытки, меняется только в разрешённом (FR-IMP-4, FR-IMP-5, FR-Q-7).
func (pl *planner) checkExisting(ctx context.Context, r importer.Row, c repo.QuestionContent, shas [][]byte, add func(col, code, value string)) error {
	cur, err := repo.GetQuestion(ctx, pl.q, *r.ID)
	if errors.Is(err, repo.ErrNotFound) || (err == nil && !canSeeOwner(pl.p, cur.OwnerClientID)) {
		add(importer.ColID, problemIDNotFound, "")
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case ownerKey(cur.OwnerClientID) != ownerKey(pl.imp.OwnerClientID):
		add(importer.ColID, problemIDOtherOwner, "")
		return nil
	case cur.TopicID != pl.imp.TopicID:
		add(importer.ColID, problemIDOtherTopic, "")
		return nil
	case !samePtr(cur.SoftwareID, pl.imp.SoftwareID):
		add(importer.ColID, problemIDOtherSoftware, "")
		return nil
	}
	used, err := repo.QuestionUsed(ctx, pl.q, cur.ID)
	if err != nil || !used {
		return err
	}
	// Использованный вопрос неизменяем: допустимы тема, «версия по», активность и недостающий
	// язык. Картинки сравниваются по содержимому — до сохранения их ID ещё нет.
	same := len(shas) == len(cur.Images)
	for i := 0; same && i < len(shas); i++ {
		same = string(shas[i]) == string(cur.Images[i].SHA256)
	}
	c.ImageIDs = slices.Clone(cur.ImageIDs)
	if !same {
		c.ImageIDs = append(c.ImageIDs, -1)
	}
	if errs := normalizeQuestion(&c); len(errs) == 0 && !keepsContent(cur.QuestionContent, c) {
		add(importer.ColID, problemQuestionUsed, "")
	}
	return nil
}

// ---------- сохранение

// ImportResult — итог сохранения.
type ImportResult struct {
	Import  repo.Import
	Created int
	Updated int
	Skipped int
}

// Commit сохраняет вопросы файла одной транзакцией: или всё, или ничего (FR-IMP-6). Строки из
// excluded пропускаются; у остальных не должно быть ошибок. Файл читается и сверяется заново,
// потому что справочники и вопросы могли измениться после предпросмотра.
func (s *Imports) Commit(ctx context.Context, p *auth.Principal, id int64, excluded []int) (ImportResult, error) {
	var res ImportResult
	err := db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		if err := repo.LockImport(ctx, tx, id); err != nil {
			return notFound(err)
		}
		imp, err := s.visible(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if imp.Status != repo.ImportPreview {
			return apierr.ErrImportNotPending
		}
		if imp.FilePath == nil {
			return apierr.ErrImportFileGone
		}
		if imp.OwnerClientID != nil {
			if err := lockActiveClient(ctx, tx, *imp.OwnerClientID); err != nil {
				return err
			}
		}
		src, closeFile, err := s.openFile(*imp.FilePath)
		if err != nil {
			return err
		}
		defer closeFile()
		plan, err := s.plan(ctx, tx, p, imp, src)
		if err != nil {
			return err
		}
		skip := map[int]bool{}
		for _, line := range excluded {
			skip[line] = true
		}
		known := map[int]bool{}
		for _, r := range plan.Rows {
			known[r.Line] = true
		}
		for _, line := range excluded {
			if !known[line] {
				return apierr.FieldErrors(map[string]string{"excluded_rows": "invalid"})
			}
		}
		res, err = s.apply(ctx, tx, p, imp, plan, skip, src)
		return err
	})
	return res, err
}

func (s *Imports) apply(ctx context.Context, tx pgx.Tx, p *auth.Principal, imp repo.Import, plan ImportPreview, excluded map[int]bool, src *importer.Source) (ImportResult, error) {
	var res ImportResult
	errRows := 0
	for _, r := range plan.Rows {
		switch {
		case excluded[r.Line]:
			res.Skipped++
			if r.HasErrors() {
				errRows++
			}
		case r.Action == ImportSkip:
			res.Skipped++
		case r.HasErrors():
			return res, apierr.ErrImportHasErrors.WithDetails(map[string]any{"rows": plan.Summary.Errors})
		}
	}
	if len(plan.Rows) == res.Skipped {
		return res, apierr.ErrImportEmpty
	}
	ids := map[string]int64{} // имя картинки → ID, чтобы не сохранять одну картинку дважды
	for _, r := range plan.Rows {
		if excluded[r.Line] || r.Action == ImportSkip {
			continue
		}
		in := r.input
		for _, name := range r.imageNames {
			id, err := s.storeArchiveImage(ctx, tx, p, imp, src, name, ids)
			if err != nil {
				return res, err
			}
			// Два имени одного файла — одна картинка: повтор в вопросе не допускается (FR-IMG-1).
			if !slices.Contains(in.ImageIDs, id) {
				in.ImageIDs = append(in.ImageIDs, id)
			}
		}
		if err := s.applyRow(ctx, tx, p, imp, r, in, &res); err != nil {
			return res, err
		}
	}
	report, err := json.Marshal(plan.allProblems())
	if err != nil {
		return res, err
	}
	if err := repo.CommitImport(ctx, tx, imp.ID, res.Created, res.Updated, res.Skipped, errRows, report, s.auth.now()); err != nil {
		return res, err
	}
	if err := repo.WriteAudit(ctx, tx, repo.AuditEntry{UserID: p.UserID, Action: "import.commit", Entity: "import", EntityID: imp.ID,
		Diff: map[string]any{"created": res.Created, "updated": res.Updated, "skipped": res.Skipped}}); err != nil {
		return res, err
	}
	var err2 error
	res.Import, err2 = repo.GetImport(ctx, tx, imp.ID)
	return res, err2
}

// applyRow создаёт или обновляет вопрос. Строка уже прошла проверки, поэтому отказ здесь —
// гонка с чужой правкой: сообщается номером строки, транзакция откатывается целиком.
func (s *Imports) applyRow(ctx context.Context, tx pgx.Tx, p *auth.Principal, imp repo.Import, r ImportRow, in QuestionInput, res *ImportResult) error {
	fail := func(err error) error {
		var ae *apierr.Error
		if errors.As(err, &ae) {
			return apierr.ErrImportRowFailed.WithDetails(map[string]any{"row": r.Line, "code": ae.Code})
		}
		return err
	}
	if errs := normalizeQuestion(&in.QuestionContent); len(errs) > 0 {
		return apierr.ErrImportRowFailed.WithDetails(map[string]any{"row": r.Line, "code": "invalid"})
	}
	if r.Action == ImportUpdate {
		if _, err := updateQuestionTx(ctx, tx, p, *r.QuestionID, in, s.auth.now()); err != nil {
			return fail(err)
		}
		res.Updated++
		return nil
	}
	q, err := createQuestionTx(ctx, tx, p, in)
	if err != nil {
		return fail(err)
	}
	if err := repo.SetQuestionImport(ctx, tx, q.ID, imp.ID); err != nil {
		return err
	}
	res.Created++
	return nil
}

// storeArchiveImage сохраняет картинку из архива за владельцем вопросов (FR-OWN-5).
func (s *Imports) storeArchiveImage(ctx context.Context, tx pgx.Tx, p *auth.Principal, imp repo.Import, src *importer.Source, name string, ids map[string]int64) (int64, error) {
	key := strings.ToLower(name)
	if id, ok := ids[key]; ok {
		return id, nil
	}
	data, err := src.Image(name)
	if err != nil {
		return 0, err
	}
	limits, err := s.auth.settings.ImageLimits(ctx)
	if err != nil {
		return 0, err
	}
	img, code := inspectImage(limits, data)
	if code != "" {
		return 0, apierr.ErrImportRowFailed.WithDetails(map[string]any{"image": name, "code": code})
	}
	img.OwnerClientID = imp.OwnerClientID
	img, _, err = storeImage(ctx, tx, s.images.blobs, img, data, p.UserID)
	if err != nil {
		return 0, err
	}
	ids[key] = img.ID
	return img.ID, nil
}
