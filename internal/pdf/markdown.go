package pdf

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Разбор Markdown вопросов и пояснений для PDF (разд. 7.2: Markdown разбирается в Go и
// передаётся в шаблон структурой). Поддержано то же, что выводит экран (FR-Q-6): абзацы,
// переносы, **жирный**, *курсив*, `код`, блоки кода, списки и цитаты. Ссылки и картинки
// разметки становятся текстом, HTML выводится как текст. Разбор упрощённый, не CommonMark:
// незакрытая разметка остаётся буквами, документ не ломается.

// Span — кусок текста строки: оформление и перенос строки после него.
type Span struct {
	T  string `json:"t"`
	B  bool   `json:"b,omitempty"`  // жирный
	I  bool   `json:"i,omitempty"`  // курсив
	C  bool   `json:"c,omitempty"`  // код
	BR bool   `json:"br,omitempty"` // перенос строки после куска
}

// Block — абзац (p), цитата (quote), блок кода (pre), маркированный (ul) или нумерованный
// (ol) список.
type Block struct {
	Kind  string   `json:"kind"`
	Spans []Span   `json:"spans,omitempty"` // p, quote
	Text  string   `json:"text,omitempty"`  // pre
	Items [][]Span `json:"items,omitempty"` // ul, ol
}

var (
	ulItem = regexp.MustCompile(`^\s{0,3}[-*+]\s+(.*)$`)
	olItem = regexp.MustCompile(`^\s{0,3}\d{1,9}[.)]\s+(.*)$`)
	quote  = regexp.MustCompile(`^\s{0,3}>\s?(.*)$`)
	fence  = regexp.MustCompile("^\\s{0,3}(```|~~~)")
)

// Markdown разбирает текст на блоки.
func Markdown(text string) []Block {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	blocks := []Block{}
	var para []string // строки текущего абзаца или цитаты
	paraKind := ""
	flush := func() {
		if len(para) > 0 {
			blocks = append(blocks, Block{Kind: paraKind, Spans: inlineLines(para)})
		}
		para, paraKind = nil, ""
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		switch {
		case fence.MatchString(line):
			flush()
			marker := fence.FindStringSubmatch(line)[1]
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), marker); i++ {
				code = append(code, lines[i])
			}
			blocks = append(blocks, Block{Kind: "pre", Text: strings.Join(code, "\n")})
		case strings.TrimSpace(line) == "":
			flush()
		case ulItem.MatchString(line) || olItem.MatchString(line):
			flush()
			kind, re := "ul", ulItem
			if !ulItem.MatchString(line) {
				kind, re = "ol", olItem
			}
			var items [][]string
			for ; i < len(lines); i++ {
				if m := re.FindStringSubmatch(lines[i]); m != nil {
					items = append(items, []string{m[1]})
					continue
				}
				// Продолжение пункта — строка с отступом.
				if l := lines[i]; strings.TrimSpace(l) != "" && (strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t")) {
					items[len(items)-1] = append(items[len(items)-1], strings.TrimSpace(l))
					continue
				}
				break
			}
			i--
			b := Block{Kind: kind}
			for _, it := range items {
				b.Items = append(b.Items, inlineLines(it))
			}
			blocks = append(blocks, b)
		case quote.MatchString(line):
			if paraKind != "quote" {
				flush()
				paraKind = "quote"
			}
			para = append(para, quote.FindStringSubmatch(line)[1])
		default:
			if paraKind != "p" {
				flush()
				paraKind = "p"
			}
			para = append(para, line)
		}
	}
	flush()
	return blocks
}

// inlineLines — строки абзаца: перенос строки — если строка кончается двумя пробелами или «\»,
// иначе строки склеиваются пробелом, как в Markdown.
func inlineLines(lines []string) []Span {
	var out []Span
	for n, line := range lines {
		hard := strings.HasSuffix(line, "  ") || strings.HasSuffix(line, `\`)
		line = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(line, " "), `\`), " ")
		if n > 0 && !out[len(out)-1].BR {
			out = append(out, Span{T: " "})
		}
		out = append(out, inline(strings.TrimLeft(line, " \t"), false, false)...)
		if hard && n < len(lines)-1 {
			if len(out) == 0 {
				out = append(out, Span{})
			}
			out[len(out)-1].BR = true
		}
	}
	return merge(out)
}

var (
	image = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	link  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// inline разбирает оформление внутри строки.
func inline(s string, bold, italic bool) []Span {
	s = image.ReplaceAllString(s, "$1")
	s = link.ReplaceAllString(s, "$1")
	var out []Span
	var text strings.Builder
	emit := func() {
		if text.Len() > 0 {
			out = append(out, Span{T: text.String(), B: bold, I: italic})
			text.Reset()
		}
	}
	for i := 0; i < len(s); {
		switch {
		case s[i] == '\\' && i+1 < len(s) && strings.ContainsRune("\\`*_[]()#+-.!>", rune(s[i+1])):
			text.WriteByte(s[i+1])
			i += 2
			continue
		case s[i] == '`':
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				emit()
				out = append(out, Span{T: s[i+1 : i+1+end], B: bold, I: italic, C: true})
				i += end + 2
				continue
			}
		case strings.HasPrefix(s[i:], "**") || strings.HasPrefix(s[i:], "__"):
			marker := s[i : i+2]
			if end := strings.Index(s[i+2:], marker); end > 0 && opens(s, i, 2) {
				emit()
				out = append(out, inline(s[i+2:i+2+end], true, italic)...)
				i += end + 4
				continue
			}
		case s[i] == '*' || s[i] == '_':
			marker := s[i : i+1]
			if end := closer(s, i+1, marker); end > i+1 && opens(s, i, 1) {
				emit()
				out = append(out, inline(s[i+1:end], bold, true)...)
				i = end + 1
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		text.WriteRune(r)
		i += size
	}
	emit()
	return out
}

// opens — разметка открывается: за ней не пробел, а «_» — не внутри слова (snake_case).
func opens(s string, i, width int) bool {
	if i+width >= len(s) || s[i+width] == ' ' {
		return false
	}
	if s[i] == '_' && i > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}
	return true
}

// closer — позиция закрывающего одиночного marker, не удвоенного и не после пробела; -1 — нет.
func closer(s string, from int, marker string) int {
	for j := from; j < len(s); j++ {
		if s[j:j+1] != marker {
			continue
		}
		if j+1 < len(s) && s[j+1:j+2] == marker {
			j++
			continue
		}
		if s[j-1] == ' ' {
			continue
		}
		if marker == "_" && j+1 < len(s) {
			r, _ := utf8.DecodeRuneInString(s[j+1:])
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
		}
		return j
	}
	return -1
}

// merge склеивает соседние куски с одинаковым оформлением.
func merge(spans []Span) []Span {
	var out []Span
	for _, s := range spans {
		if n := len(out); n > 0 && !out[n-1].BR && out[n-1].B == s.B && out[n-1].I == s.I && out[n-1].C == s.C {
			out[n-1].T += s.T
			out[n-1].BR = s.BR
			continue
		}
		out = append(out, s)
	}
	return out
}

// Plain — текст без разметки одной строкой абзацев: для XLSX, где оформления нет.
func Plain(text string) string {
	var parts []string
	spansText := func(spans []Span) string {
		var b strings.Builder
		for _, s := range spans {
			b.WriteString(s.T)
			if s.BR {
				b.WriteByte('\n')
			}
		}
		return b.String()
	}
	for _, b := range Markdown(text) {
		switch b.Kind {
		case "pre":
			parts = append(parts, b.Text)
		case "ul", "ol":
			for n, it := range b.Items {
				mark := "•"
				if b.Kind == "ol" {
					mark = strconv.Itoa(n+1) + "."
				}
				parts = append(parts, mark+" "+spansText(it))
			}
		default:
			parts = append(parts, spansText(b.Spans))
		}
	}
	return strings.Join(parts, "\n")
}
