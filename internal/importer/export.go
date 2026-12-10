package importer

import (
	"archive/zip"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Выгрузка вопросов темы для повторного импорта (FR-IMP-9): та же книга, что и шаблон, со
// строками вопросов и заполненной колонкой ID. Картинки кладутся в images/ ZIP-архива.

// ExportImage — картинка вопроса в архиве выгрузки. Open вызывается при записи архива, чтобы
// не держать все картинки в памяти.
type ExportImage struct {
	Name string // имя в images/, его же пишет колонка «Картинка»
	Open func() ([]byte, error)
}

// ExportBook собирает книгу выгрузки. Тип пишется словами, «Активен» — «да» или «нет»
// всегда, чтобы повторная загрузка не включила отключённые вопросы.
func ExportBook(rows []Row, topic string) ([]byte, error) {
	cells := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		cells = append(cells, exportCells(r))
	}
	intro := []string{
		fmt.Sprintf("Выгрузка вопросов темы «%s»: %d шт. Колонка ID заполнена номерами вопросов в системе — не меняйте её.", topic, len(rows)),
		"Чтобы обновить вопросы, исправьте файл и загрузите его на экране импорта в режиме «обновить существующие»: тему, владельца и ПО выбирать не нужно, они у вопросов не меняются. Вопросы, которые уже попадали в попытки, при загрузке не обновляются (кроме добавления перевода и активности).",
		"Если правите только тексты, можно загрузить один этот .xlsx, без ZIP: картинки с именами из выгрузки (q<ID>_<номер>) останутся прежними. Чтобы заменить картинку, положите новый файл в папку images/ ZIP-архива и укажите его имя. Если очистить ячейку «Картинка», картинки у вопроса будут удалены.",
		"Новые вопросы в этом режиме не создаются: строки без ID пропускаются. Новые вопросы загружайте отдельным файлом в режиме «добавить новые».",
	}
	return workbook(cells, "Выгрузка вопросов", intro)
}

func exportCells(r Row) map[string]string {
	m := map[string]string{}
	put := func(col string, v *string) {
		if v != nil {
			m[col] = *v
		}
	}
	put(ColQuestion, r.Text)
	put(ColQuestionKK, r.TextKK)
	switch r.Type {
	case "single":
		m[ColType] = "один"
	case "multi":
		m[ColType] = "несколько"
	}
	var correct []string
	for i, o := range r.Options {
		put(OptionColumn(i+1, false), o.Text)
		put(OptionColumn(i+1, true), o.TextKK)
		if o.Correct {
			correct = append(correct, strconv.Itoa(i+1))
		}
	}
	m[ColCorrect] = strings.Join(correct, ";")
	m[ColWeight] = strconv.FormatFloat(r.Weight, 'f', -1, 64)
	if r.Difficulty != nil {
		m[ColDifficulty] = strconv.Itoa(*r.Difficulty)
	}
	if len(r.Images) > 0 {
		m[ColImage] = strings.Join(r.Images, ";")
	}
	put(ColExplanation, r.Explanation)
	put(ColExplanationK, r.ExplanationKK)
	m[ColActive] = "нет"
	if r.Active {
		m[ColActive] = "да"
	}
	if r.ID != nil {
		m[ColID] = strconv.FormatInt(*r.ID, 10)
	}
	return m
}

// WriteExportZip пишет архив выгрузки: книга name в корне и картинки в images/ — в том виде,
// в каком его принимает импорт.
func WriteExportZip(w io.Writer, name string, book []byte, images []ExportImage) error {
	zw := zip.NewWriter(w)
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	if _, err := f.Write(book); err != nil {
		return err
	}
	for _, img := range images {
		data, err := img.Open()
		if err != nil {
			return err
		}
		// Картинки уже сжаты: Store не тратит время на повторное сжатие.
		f, err := zw.CreateHeader(&zip.FileHeader{Name: imagesDir + img.Name, Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			return err
		}
	}
	return zw.Close()
}
