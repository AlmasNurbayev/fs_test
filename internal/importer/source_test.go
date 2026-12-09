package importer

import (
	"archive/zip"
	"bytes"
	"fmt"
	"slices"
	"testing"
)

func oneQuestion(t *testing.T, picture string) []byte {
	return book(t, "Вопросы", [][]any{header, {"", "", "", "В", "", "", "а", "б", "", "", "", "", 1, "", "", picture}})
}

// FR-IMG-8, разд. 5.1: ZIP — книга в корне и картинки в images/; имя из таблицы ищется без учёта регистра.
func TestArchiveWithImages(t *testing.T) {
	png := []byte("\x89PNG-тест")
	z := archive(t, map[string][]byte{
		"вопросы.xlsx":      oneQuestion(t, "Otpusk.PNG; second.png"),
		"images/otpusk.png": png,
		"images/second.png": []byte("2"),
		"__MACOSX/._x.xlsx": []byte("мусор"),
		".DS_Store":         []byte("мусор"),
	})
	src, err := Open(z)
	if err != nil || !src.Archive {
		t.Fatalf("%v", err)
	}
	p, err := Parse(src)
	if err != nil || len(p.Problems) != 0 {
		t.Fatalf("%v %v", err, p.Problems)
	}
	if got := p.Rows[0].Images; !slices.Equal(got, []string{"Otpusk.PNG", "second.png"}) {
		t.Errorf("картинки строки: %v", got)
	}
	data, err := src.Image("Otpusk.PNG")
	if err != nil || !bytes.Equal(data, png) {
		t.Errorf("картинка: %q %v", data, err)
	}
	if got := src.ImageNames(); !slices.Equal(got, []string{"otpusk.png", "second.png"}) {
		t.Errorf("имена: %v", got)
	}
}

// FR-IMP-4: «картинка не найдена в архиве» — ошибка строки; без архива картинки назвать нельзя.
func TestImageProblems(t *testing.T) {
	z := archive(t, map[string][]byte{"q.xlsx": oneQuestion(t, "нет.png; a.png; A.PNG"), "images/a.png": []byte("1")})
	p, err := parseBook(t, z)
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(p, 2); !slices.Equal(got, []string{"Картинка:image_missing", "Картинка:image_repeat"}) {
		t.Errorf("архив: %v", got)
	}
	p, err = parseBook(t, oneQuestion(t, "a.png"))
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(p, 2); !slices.Equal(got, []string{"Картинка:images_no_archive"}) {
		t.Errorf("без архива: %v", got)
	}
	// Больше десяти картинок у вопроса (FR-IMG-1).
	names, files := "", map[string][]byte{}
	for i := range 11 {
		names += fmt.Sprintf("p%d.png;", i)
		files[fmt.Sprintf("images/p%d.png", i)] = []byte("1")
	}
	files["q.xlsx"] = oneQuestion(t, names)
	p, err = parseBook(t, archive(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(p, 2); !slices.Equal(got, []string{"Картинка:images_count"}) {
		t.Errorf("много картинок: %v", got)
	}
}

func TestArchiveStructure(t *testing.T) {
	q := oneQuestion(t, "")
	cases := []struct {
		name, code string
		files      map[string][]byte
	}{
		{"нет книги", CodeNoXLSX, map[string][]byte{"images/a.png": []byte("1")}},
		{"книга не в корне", CodeNoXLSX, map[string][]byte{"папка/q.xlsx": q}},
		{"две книги", CodeManyXLSX, map[string][]byte{"a.xlsx": q, "b.xlsx": q}},
		{"обход каталога", CodeUnsafePath, map[string][]byte{"q.xlsx": q, "images/../../etc/passwd": []byte("x")}},
		{"абсолютный путь", CodeUnsafePath, map[string][]byte{"q.xlsx": q, "/etc/passwd": []byte("x")}},
		{"обратный слеш", CodeUnsafePath, map[string][]byte{"q.xlsx": q, `images\..\x.png`: []byte("x")}},
		{"буква диска", CodeUnsafePath, map[string][]byte{"q.xlsx": q, "C:/x.png": []byte("x")}},
		{"битая книга", CodeXLSXInvalid, map[string][]byte{"q.xlsx": []byte("не книга")}},
	}
	for _, c := range cases {
		_, err := parseBook(t, archive(t, c.files))
		if got := fileCode(t, err); got != c.code {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}

// README, «Защита»: ZIP защищён от zip-bomb. Заявленные размеры суммируются, реальный объём
// при чтении ограничен, число записей тоже.
func TestZipBombDefence(t *testing.T) {
	q := oneQuestion(t, "")
	// Много записей.
	many := map[string][]byte{"q.xlsx": q}
	for i := 0; i <= MaxZipEntries; i++ {
		many[fmt.Sprintf("images/%d.png", i)] = nil
	}
	if _, err := Open(archive(t, many)); fileCode(t, err) != CodeTooManyEntries {
		t.Errorf("записи: %v", err)
	}
	// Картинка не читается дальше лимита, даже если заявлено меньше.
	big := bytes.Repeat([]byte{0}, MaxImageFileBytes+1)
	src, err := Open(archive(t, map[string][]byte{"q.xlsx": oneQuestion(t, "big.png"), "images/big.png": big}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Image("big.png"); err == nil {
		t.Error("картинка больше лимита прочитана")
	}
	if _, err := src.Image("нет.png"); err == nil {
		t.Error("несуществующая картинка")
	}
	// Книга внутри архива больше лимита.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("q.xlsx")
	_, _ = w.Write(bytes.Repeat([]byte{'x'}, MaxXLSXBytes+1))
	_ = zw.Close()
	if _, err := Open(buf.Bytes()); fileCode(t, err) != CodeXLSXTooLarge {
		t.Errorf("большая книга: %v", err)
	}
}

// Подделанный заголовок: заявлено мало, а внутри много. Проверка идёт по реально прочитанному.
func TestForgedSize(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: "images/a.png", Method: zip.Deflate}
	w, _ := zw.CreateHeader(hdr)
	_, _ = w.Write(bytes.Repeat([]byte{0}, MaxImageFileBytes+10))
	q, _ := zw.Create("q.xlsx")
	_, _ = q.Write(oneQuestion(t, "a.png"))
	_ = zw.Close()
	src, err := Open(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Image("a.png"); err == nil {
		t.Error("распакованная картинка больше лимита принята")
	}
}

// Тип файла определяет содержимое, а не расширение: настоящий XLSX открывается и без него.
func TestOpenWorkbookByContent(t *testing.T) {
	src, err := Open(oneQuestion(t, ""))
	if err != nil || src.Archive {
		t.Fatalf("%v", err)
	}
}
