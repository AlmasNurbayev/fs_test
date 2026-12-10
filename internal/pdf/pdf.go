// Package pdf собирает PDF через Typst CLI (решение 62, FR-RE-2, FR-RE-3).
//
// Шаблоны `.typ` и шрифты встроены в бинарник. Для каждого документа создаётся временный
// каталог задания: в нём шаблон, общий модуль lib.typ, данные data.json и файлы (логотип).
// Typst запускается с `--root` на этот каталог, без системных шрифтов и пакетов из сети,
// с таймаутом и ограничением числа одновременных запусков. Пользовательский текст попадает
// в документ только через JSON: строки из data.json Typst выводит как текст, не как разметку.
package pdf

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.typ
var templates embed.FS

//go:embed fonts/*.ttf
var fonts embed.FS

// TypstVersion — минорная версия Typst, под которую написаны шаблоны; патч-версия закреплена
// в Dockerfile и CI.
const TypstVersion = "0.15"

// Пределы запуска: один документ собирается за десятки миллисекунд (NFR-P-6), таймаут
// защищает от зависшего процесса, а ограничение параллельности — от перегрузки сервера.
const (
	DefaultTimeout  = 20 * time.Second
	DefaultParallel = 4
)

// ErrUnavailable — Typst не найден или не той версии.
var ErrUnavailable = errors.New("pdf: typst недоступен")

// Renderer запускает Typst. Безопасен для одновременного использования.
type Renderer struct {
	bin     string
	fontDir string
	jobsDir string
	timeout time.Duration
	slots   chan struct{}
	version string
}

// Version — полная версия Typst, например «typst 0.15.1 (9dfd3a08)».
func (r *Renderer) Version() string { return r.version }

// New находит typst в PATH, проверяет версию и раскладывает шрифты в tempDir/pdf/fonts.
func New(ctx context.Context, tempDir string, parallel int, timeout time.Duration) (*Renderer, error) {
	bin, err := exec.LookPath("typst")
	if err != nil {
		return nil, fmt.Errorf("%w: не найден в PATH", ErrUnavailable)
	}
	// bin — из PATH сервера, аргументы постоянные.
	out, err := exec.CommandContext(ctx, bin, "--version").Output() //nolint:gosec // G204: см. выше
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	version := strings.TrimSpace(string(out))
	if !versionOK(version) {
		return nil, fmt.Errorf("%w: %q, нужна %s.x", ErrUnavailable, version, TypstVersion)
	}
	base := filepath.Join(tempDir, "pdf")
	fontDir := filepath.Join(base, "fonts")
	jobsDir := filepath.Join(base, "jobs")
	for _, d := range []string{fontDir, jobsDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := fs.WalkDir(fonts, "fonts", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fonts.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(fontDir, d.Name()), data, 0o600)
	}); err != nil {
		return nil, err
	}
	if parallel < 1 {
		parallel = 1
	}
	return &Renderer{
		bin: bin, fontDir: fontDir, jobsDir: jobsDir, timeout: timeout,
		slots: make(chan struct{}, parallel), version: version,
	}, nil
}

var versionRe = regexp.MustCompile(`^typst (\d+)\.(\d+)\.`)

// versionOK — та же минорная версия, что у шаблонов: синтаксис Typst между ними меняется.
func versionOK(v string) bool {
	m := versionRe.FindStringSubmatch(v)
	return m != nil && m[1]+"."+m[2] == TypstVersion
}

// Doc — документ: шаблон из templates/ без расширения, данные для data.json, файлы задания
// (имя → содержимое; имена — только латиница, цифры, точка, дефис) и время выгрузки —
// оно же дата в свойствах PDF.
type Doc struct {
	Template string
	Data     any
	Files    map[string][]byte
	Created  time.Time
}

var fileName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)

// Render собирает PDF.
func (r *Renderer) Render(ctx context.Context, d Doc) ([]byte, error) {
	main, err := templates.ReadFile("templates/" + d.Template + ".typ")
	if err != nil {
		return nil, fmt.Errorf("pdf: нет шаблона %q", d.Template)
	}
	lib, err := templates.ReadFile("templates/lib.typ")
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(d.Data)
	if err != nil {
		return nil, err
	}
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	dir, err := r.jobDir()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	files := map[string][]byte{"main.typ": main, "lib.typ": lib, "data.json": data}
	for name, b := range d.Files {
		if !fileName.MatchString(name) || files[name] != nil {
			return nil, fmt.Errorf("pdf: недопустимое имя файла %q", name)
		}
		files[name] = b
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	empty := filepath.Join(dir, "packages") // пакеты не загружаются: каталоги пустые
	// Аргументы — пути каталога задания и шаблона из embed; данные пользователя — только в data.json.
	cmd := exec.CommandContext(ctx, r.bin, "compile", //nolint:gosec // G204: см. выше
		"--root", dir,
		"--font-path", r.fontDir, "--ignore-system-fonts",
		"--package-path", empty, "--package-cache-path", empty,
		"--creation-timestamp", strconv.FormatInt(d.Created.Unix(), 10),
		"--diagnostic-format", "short",
		filepath.Join(dir, "main.typ"), "-")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH")}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("pdf: %s: превышено время %v", d.Template, r.timeout)
		}
		return nil, fmt.Errorf("pdf: %s: %w: %s", d.Template, err, strings.TrimSpace(stderr.String()))
	}
	if !bytes.HasPrefix(stdout.Bytes(), []byte("%PDF-")) {
		return nil, fmt.Errorf("pdf: %s: Typst вернул не PDF", d.Template)
	}
	return stdout.Bytes(), nil
}

func (r *Renderer) jobDir() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	dir := filepath.Join(r.jobsDir, hex.EncodeToString(b[:]))
	return dir, os.Mkdir(dir, 0o700)
}
