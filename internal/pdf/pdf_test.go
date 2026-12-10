package pdf

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// newRenderer — Typst из PATH; без него тест пропускается (нужен для `task test-integration`
// и в образе API, см. README).
func newRenderer(t *testing.T, timeout time.Duration) *Renderer {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst не найден в PATH")
	}
	r, err := New(context.Background(), t.TempDir(), 2, timeout)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func sample(rows [][]any) Doc {
	return Doc{
		Template: "sample",
		Created:  time.Date(2026, 12, 10, 9, 5, 0, 0, time.UTC),
		Data: map[string]any{
			"info": map[string]any{
				"title": "Образец", "login": "admin", "exported_at": "10.12.2026 14:05",
				"organizer": "ТОО «Организатор»", "logo": nil,
				"meta": [][2]string{{"Клиент", "Әлем Қазақстан"}},
			},
			"body": map[string]any{"requisites": "БИН 123\nАлматы", "rows": rows, "annulled": []int{1}},
		},
	}
}

func TestRender(t *testing.T) {
	r := newRenderer(t, DefaultTimeout)
	// Пользовательский текст с разметкой Typst выводится как текст и документ не ломает.
	rows := [][]any{
		{"Әлиханов Ғалым", "#set page(width: 1pt)", "3", "50", map[string]string{"t": "сдал", "tone": "ok"}},
		{`$x$ ] #panic("x")`, "<b>x</b>", "0", "0", map[string]string{"t": "Аннулирован", "tone": "annulled"}},
	}
	out, err := r.Render(context.Background(), sample(rows))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatalf("не PDF: %q", out[:min(len(out), 20)])
	}
	// Шрифт встроен в файл (FR-RE-2).
	if !bytes.Contains(out, []byte("DejaVuSans")) {
		t.Error("шрифт DejaVu Sans не встроен")
	}
}

func TestRenderRejects(t *testing.T) {
	r := newRenderer(t, DefaultTimeout)
	if _, err := r.Render(context.Background(), Doc{Template: "nope"}); err == nil {
		t.Error("неизвестный шаблон принят")
	}
	d := sample(nil)
	d.Files = map[string][]byte{"../logo.png": {1}}
	if _, err := r.Render(context.Background(), d); err == nil || !strings.Contains(err.Error(), "имя файла") {
		t.Errorf("путь вне каталога задания: %v", err)
	}
	d.Files = map[string][]byte{"main.typ": {1}}
	if _, err := r.Render(context.Background(), d); err == nil {
		t.Error("файл задания подменил шаблон")
	}
}

func TestRenderCanceled(t *testing.T) {
	r := newRenderer(t, DefaultTimeout)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Render(ctx, sample(nil)); !errors.Is(err, context.Canceled) && err == nil {
		t.Error("отменённый запрос собрал документ")
	}
}

func TestVersionOK(t *testing.T) {
	for v, ok := range map[string]bool{
		"typst 0.15.1 (9dfd3a08)": true,
		"typst 0.15.0":            true,
		"typst 0.14.2 (b33de9de)": false,
		"typst 1.15.0":            false,
		"something":               false,
	} {
		if versionOK(v) != ok {
			t.Errorf("%q: ожидалось %v", v, ok)
		}
	}
}
