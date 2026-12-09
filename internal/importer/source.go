// Package importer разбирает файл импорта вопросов: XLSX или ZIP с картинками (разд. 5
// требований). Пакет не знает ни про HTTP, ни про базу: он читает файл, проверяет его
// устройство и синтаксис ячеек. Проверки по справочникам и правила содержимого вопроса —
// в сервисе (FR-IMP-4).
package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

// Лимиты файла (FR-IMP-8) и защита от zip-bomb (разд. 6.2 требований, README «Защита»).
const (
	MaxXLSXBytes      = 20 << 20  // сам .xlsx
	MaxZipBytes       = 200 << 20 // загружаемый .zip
	MaxQuestions      = 5000      // вопросов за один импорт
	MaxZipEntries     = 20000     // записей в архиве
	MaxUnpackedBytes  = 1 << 30   // сумма заявленных размеров записей: больше — это бомба
	MaxImageFileBytes = 20 << 20  // одна картинка; свой лимит по настройкам проверяет сервис картинок
	imagesDir         = "images/"
)

// FileError — файл не годится целиком (в отличие от Problem, привязанной к строке).
type FileError struct {
	Code   string // стабильный код для ответа API
	Detail string // подробности для журнала; пользователю не показываются как есть
}

func (e *FileError) Error() string {
	if e.Detail == "" {
		return "импорт: " + e.Code
	}
	return "импорт: " + e.Code + ": " + e.Detail
}

// Коды ошибок файла.
const (
	CodeNotSpreadsheet = "not_spreadsheet" // не XLSX и не ZIP
	CodeUnsafePath     = "zip_unsafe_path"
	CodeTooManyEntries = "zip_too_many_entries"
	CodeTooLarge       = "zip_too_large"
	CodeNoXLSX         = "zip_no_xlsx"
	CodeManyXLSX       = "zip_many_xlsx"
	CodeXLSXTooLarge   = "xlsx_too_large"
	CodeXLSXInvalid    = "xlsx_invalid"
	CodeSheetNotFound  = "sheet_not_found"
	CodeNoHeader       = "no_header"
	CodeMissingColumn  = "missing_column"
	CodeDuplicateCol   = "duplicate_column"
	CodeTooManyRows    = "too_many_rows"
	CodeNoRows         = "no_rows"
)

func fileErr(code, format string, args ...any) *FileError {
	return &FileError{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Source — открытый файл импорта: книга XLSX и, если пришёл архив, картинки из images/.
type Source struct {
	xlsx   []byte
	images map[string]*zip.File // ключ — путь внутри images/ в нижнем регистре
	names  map[string]string    // нижний регистр → имя как в архиве
	// Archive — файл был ZIP-архивом.
	Archive bool
}

// Open открывает файл из памяти.
func Open(data []byte) (*Source, error) {
	return OpenReaderAt(bytes.NewReader(data), int64(len(data)))
}

// OpenReaderAt определяет тип файла по содержимому, а не по расширению (README, «Защита»,
// п. 6): и XLSX, и ZIP — это ZIP-контейнеры, различаются они составом. Файл остаётся открытым
// у вызывающего: картинки читаются из него по требованию, пока жив Source.
func OpenReaderAt(r io.ReaderAt, size int64) (*Source, error) {
	if size > MaxZipBytes {
		return nil, fileErr(CodeTooLarge, "%d байт", size)
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fileErr(CodeNotSpreadsheet, "%v", err)
	}
	if isWorkbook(zr) {
		if size > MaxXLSXBytes {
			return nil, fileErr(CodeXLSXTooLarge, "%d байт", size)
		}
		data, err := io.ReadAll(io.NewSectionReader(r, 0, size))
		if err != nil {
			return nil, fileErr(CodeXLSXInvalid, "%v", err)
		}
		return &Source{xlsx: data}, nil
	}
	return openArchive(zr)
}

// isWorkbook — внутри книга Excel: она держит [Content_Types].xml и xl/workbook.xml.
func isWorkbook(zr *zip.Reader) bool {
	var types, book bool
	for _, f := range zr.File {
		switch f.Name {
		case "[Content_Types].xml":
			types = true
		case "xl/workbook.xml":
			book = true
		}
	}
	return types && book
}

func openArchive(zr *zip.Reader) (*Source, error) {
	if len(zr.File) > MaxZipEntries {
		return nil, fileErr(CodeTooManyEntries, "%d записей", len(zr.File))
	}
	s := &Source{Archive: true, images: map[string]*zip.File{}, names: map[string]string{}}
	var books []*zip.File
	var unpacked uint64
	for _, f := range zr.File {
		if err := checkEntryName(f.Name); err != nil {
			return nil, err
		}
		unpacked += f.UncompressedSize64
		if unpacked > MaxUnpackedBytes {
			return nil, fileErr(CodeTooLarge, "распаковано больше %d байт", int64(MaxUnpackedBytes))
		}
		if f.FileInfo().IsDir() || ignoredEntry(f.Name) {
			continue
		}
		if f.Mode()&0o170000 == 0o120000 { // символическая ссылка
			return nil, fileErr(CodeUnsafePath, "ссылка %q", f.Name)
		}
		low := strings.ToLower(f.Name)
		switch {
		case !strings.Contains(f.Name, "/") && strings.HasSuffix(low, ".xlsx"):
			books = append(books, f)
		case strings.HasPrefix(low, imagesDir):
			key := strings.TrimPrefix(low, imagesDir)
			if _, dup := s.images[key]; !dup { // при двух регистрах берётся первая запись
				s.images[key] = f
				s.names[key] = strings.TrimPrefix(f.Name, f.Name[:len(imagesDir)])
			}
		}
	}
	switch len(books) {
	case 0:
		return nil, fileErr(CodeNoXLSX, "")
	case 1:
	default:
		return nil, fileErr(CodeManyXLSX, "%d файлов", len(books))
	}
	if books[0].UncompressedSize64 > MaxXLSXBytes {
		return nil, fileErr(CodeXLSXTooLarge, "%d байт", books[0].UncompressedSize64)
	}
	data, err := readEntry(books[0], MaxXLSXBytes)
	if err != nil {
		return nil, fileErr(CodeXLSXInvalid, "%v", err)
	}
	s.xlsx = data
	return s, nil
}

// checkEntryName отвергает имена, которые могли бы выйти за пределы папки при распаковке на
// диск: «..», абсолютные пути, обратные слеши и буквы дисков. Файлы мы на диск не
// распаковываем, но такой архив — признак атаки, и принимать его незачем.
func checkEntryName(name string) *FileError {
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') {
		return fileErr(CodeUnsafePath, "%q", name)
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return fileErr(CodeUnsafePath, "%q", name)
		}
	}
	return nil
}

// ignoredEntry — служебные файлы, которые добавляют проводники и архиваторы.
func ignoredEntry(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(name, "__MACOSX/") || base == ".DS_Store" || base == "Thumbs.db" || strings.HasPrefix(base, "~$")
}

// readEntry читает запись целиком, но не больше limit байт: заявленный в заголовке размер
// можно подделать, поэтому реальный объём считается при чтении.
func readEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("запись больше допустимого размера")
	}
	return data, nil
}

// HasImage — есть ли в архиве картинка с таким именем (регистр не важен: имена в таблице
// и в архиве часто расходятся только им).
func (s *Source) HasImage(name string) bool {
	_, ok := s.images[strings.ToLower(name)]
	return ok
}

// Image возвращает содержимое картинки из архива.
func (s *Source) Image(name string) ([]byte, error) {
	f, ok := s.images[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("картинки %q нет в архиве", name)
	}
	return readEntry(f, MaxImageFileBytes)
}

// ImageNames — имена картинок архива по алфавиту.
func (s *Source) ImageNames() []string {
	out := make([]string, 0, len(s.names))
	for _, n := range s.names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
