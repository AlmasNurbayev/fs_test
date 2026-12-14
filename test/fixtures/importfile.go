// Package fixtures собирает файлы импорта вопросов для E2E и нагрузочного теста: книгу Excel
// по формату разд. 5 требований и ZIP с картинками в images/.
package fixtures

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/xuri/excelize/v2"
)

// Header — колонки листа «Вопросы» в порядке шаблона.
var Header = []any{"ID", "Вопрос", "Вопрос (каз)", "Тип", "Ответ 1", "Ответ 2", "Ответ 3",
	"Ответ 1 (каз)", "Ответ 2 (каз)", "Ответ 3 (каз)", "Правильные", "Баллы", "Сложность", "Картинка",
	"Пояснение", "Пояснение (каз)", "Активен"}

// Book — книга Excel с листом «Вопросы»: заголовок и строки в порядке Header.
func Book(rows [][]any) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", "Вопросы"); err != nil {
		return nil, err
	}
	for i, row := range append([][]any{Header}, rows...) {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return nil, err
		}
		if err := f.SetSheetRow("Вопросы", cell, &row); err != nil {
			return nil, err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Zip — архив импорта: книга в корне и картинки в images/ (ключ — имя файла картинки).
func Zip(book []byte, images map[string][]byte) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	files := map[string][]byte{"вопросы.xlsx": book}
	for name, data := range images {
		files["images/"+name] = data
	}
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// PNG — простая картинка-схема: белое поле и линия, оттенок зависит от seed, чтобы картинки
// разных вопросов не совпадали (одинаковые сервис хранит один раз).
func PNG(seed int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	line := color.RGBA{R: byte(seed * 37 % 256), G: 0x5f, B: 0xbf, A: 0xff} //nolint:gosec // G115: остаток от 256 в байт помещается
	for x := 10; x < 110; x++ {
		img.Set(x, 30, line)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
