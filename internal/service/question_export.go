package service

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
	"github.com/AlmasNurbayev/fs_test/internal/auth"
	"github.com/AlmasNurbayev/fs_test/internal/db"
	"github.com/AlmasNurbayev/fs_test/internal/importer"
	"github.com/AlmasNurbayev/fs_test/internal/repo"
)

// Export — готовая выгрузка вопросов темы (FR-IMP-9): XLSX, если картинок нет, иначе ZIP с
// книгой и папкой images/. Write пишет файл в w; картинки читаются из базы по одной.
type Export struct {
	FileName    string
	ContentType string
	Questions   int
	Images      int
	Write       func(w io.Writer) error
}

// Типы содержимого выгрузки.
const (
	ContentTypeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	ContentTypeZip  = "application/zip"
)

// imageExt — расширение картинки в архиве по её типу (разд. 5.6 требований).
var imageExt = map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp"}

// ExportTopic выгружает вопросы одной темы без подтем для повторного импорта (FR-IMP-9):
// колонка ID заполнена, отключённые вопросы выгружаются с «Активен» = «нет». ПО и версии не
// выгружаются — при импорте они задаются в форме (решение 104). Материал клиента выгружается
// (FR-OWN-4), но только тем, кто видит этого клиента; выгрузка пишется в журнал действий.
func (s *Imports) ExportTopic(ctx context.Context, p *auth.Principal, topicID int64) (Export, error) {
	if err := s.allow(p); err != nil {
		return Export{}, err
	}
	var out Export
	var topic repo.Topic
	var questions []repo.ExportQuestion
	// Одна транзакция «только чтение» с повторяемым чтением: строки, варианты и картинки — из
	// одного снимка, даже если тему в это время правят.
	err := pgx.BeginTxFunc(ctx, s.auth.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		t, err := repo.GetTopic(ctx, tx, topicID)
		if err != nil {
			return notFound(err)
		}
		if !canSeeOwner(p, t.OwnerClientID) {
			return apierr.ErrNotFound
		}
		topic = t
		questions, err = repo.ExportQuestions(ctx, tx, topicID)
		return err
	})
	if err != nil {
		return out, err
	}

	rows := make([]importer.Row, 0, len(questions))
	var images []importer.ExportImage
	for _, q := range questions {
		row := importer.Row{ID: &q.ID, Text: q.Text, TextKK: q.TextKK, Type: q.Type, Weight: q.Weight, Difficulty: q.Difficulty,
			Explanation: q.Explanation, ExplanationKK: q.ExplanationKK, Active: q.IsActive}
		for _, o := range q.Options {
			row.Options = append(row.Options, importer.Option{Text: o.Text, TextKK: o.TextKK, Correct: o.IsCorrect})
		}
		for n, img := range q.Images {
			name := fmt.Sprintf("q%d_%d.%s", q.ID, n+1, imageExt[img.Mime])
			row.Images = append(row.Images, name)
			id := img.ID
			images = append(images, importer.ExportImage{Name: name, Open: func() ([]byte, error) {
				return s.images.blobs.Get(ctx, s.auth.pool, id)
			}})
		}
		rows = append(rows, row)
	}
	book, err := importer.ExportBook(rows, topic.Name)
	if err != nil {
		return out, err
	}
	base := exportFileName(topic.Name)
	out = Export{FileName: base + ".xlsx", ContentType: ContentTypeXLSX, Questions: len(rows), Images: len(images),
		Write: func(w io.Writer) error {
			_, err := w.Write(book)
			return err
		}}
	if len(images) > 0 {
		out.FileName, out.ContentType = base+".zip", ContentTypeZip
		out.Write = func(w io.Writer) error { return importer.WriteExportZip(w, base+".xlsx", book, images) }
	}
	err = db.InTx(ctx, s.auth.pool, func(tx pgx.Tx) error {
		return repo.WriteAudit(ctx, tx, repo.AuditEntry{UserID: p.UserID, Action: "topic.export", Entity: "topic", EntityID: topicID,
			Diff: map[string]any{"questions": out.Questions, "images": out.Images}})
	})
	return out, err
}

// exportFileName — имя файла выгрузки по названию темы без символов, запрещённых в именах
// файлов Windows и macOS.
func exportFileName(topic string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < ' ' {
			return '_'
		}
		return r
	}, strings.TrimSpace(topic))
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	if name == "" {
		name = "Вопросы"
	}
	return name + " — вопросы"
}

// exportedImageName — имя картинки в выгрузке: q<ID вопроса>_<номер>.<расширение>.
var exportedImageName = regexp.MustCompile(`^q(\d+)_(\d+)\.([a-z]+)$`)

// keptImages находит в строке обновления картинки, названные именем из выгрузки этого же
// вопроса, файла которых в загрузке нет: они остаются прежними, и правку текста можно вернуть
// одним .xlsx без ZIP (решение 112). Ключ — имя в нижнем регистре. Чужое или неизвестное имя
// не подходит: о нём сообщает разбор.
func keptImages(r importer.Row, cur *repo.Question, src *importer.Source) map[string]repo.Image {
	if cur == nil || r.ID == nil || len(r.Images) == 0 {
		return nil
	}
	var kept map[string]repo.Image
	for _, name := range r.Images {
		key := strings.ToLower(strings.TrimSpace(name))
		if src.HasImage(name) {
			continue // файл приложен — это новая картинка
		}
		m := exportedImageName.FindStringSubmatch(key)
		if m == nil {
			continue
		}
		id, err1 := strconv.ParseInt(m[1], 10, 64)
		n, err2 := strconv.Atoi(m[2])
		if err1 != nil || err2 != nil || id != cur.ID || n < 1 || n > len(cur.Images) || imageExt[cur.Images[n-1].Mime] != m[3] {
			continue
		}
		if kept == nil {
			kept = map[string]repo.Image{}
		}
		kept[key] = cur.Images[n-1]
	}
	return kept
}

// dropKeptImageProblems убирает «нет архива» и «картинка не найдена» для картинок, которые
// остаются прежними.
func dropKeptImageProblems(problems []importer.Problem, kept map[string]repo.Image) []importer.Problem {
	if len(kept) == 0 {
		return problems
	}
	return slices.DeleteFunc(problems, func(p importer.Problem) bool {
		_, ok := kept[strings.ToLower(strings.TrimSpace(p.Value))]
		return ok && p.Column == importer.ColImage && (p.Code == importer.ProblemImagesNoZip || p.Code == importer.ProblemImageMissing)
	})
}
