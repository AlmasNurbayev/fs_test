// Общее оформление всех PDF (FR-RE-2, FR-RE-3, FR-LANG-9). Данные — только из data.json:
// строки JSON выводятся как текст, разметкой они не становятся.
//
// info: title, meta (пары «подпись — значение»), landscape, login, exported_at,
// organizer (строка или none), logo (имя файла задания или none), warning (строка или none),
// requisites (реквизиты организатора — в протоколах и сертификатах, FR-RE-7).

#let muted = luma(100)

// Распределение результатов по 10 % (FR-RJ-1): столбики и под ними числа попыток.
#let dist(counts) = {
  let top = calc.max(1, ..counts)
  box(grid(
    columns: counts.map(_ => 9pt), rows: (10pt, auto), column-gutter: 1pt, row-gutter: 1pt,
    ..counts.map(n => box(width: 9pt, height: 10pt, place(bottom, rect(width: 9pt, height: 10pt * n / top, fill: rgb("#5b7db1"), stroke: none)))),
    ..counts.map(n => align(center, text(5.5pt, fill: muted, str(n)))),
  ))
}

// Ячейка таблицы: строка или словарь { t, tone, sub, dist }; tone: annulled (красная метка),
// ok, bad, strong, muted; sub — вторая строка мелким серым; dist — распределение.
#let cell(c) = {
  if type(c) == str { c } else if type(c) == int or type(c) == float { str(c) } else {
    let t = c.at("t", default: "")
    let tone = c.at("tone", default: none)
    if tone == "annulled" { text(fill: rgb("#c62828"), weight: "bold", t) }
    else if tone == "ok" { text(fill: rgb("#2e7d32"), t) }
    else if tone == "bad" { text(fill: rgb("#c62828"), t) }
    else if tone == "strong" { strong(t) }
    else if tone == "muted" { text(fill: muted, t) }
    else { t }
    let sub = c.at("sub", default: none)
    if sub != none and sub != "" { linebreak(); text(7.5pt, fill: muted, sub) }
    let d = c.at("dist", default: none)
    if d != none { dist(d) }
  }
}

// Таблица с повтором шапки на каждой странице; строки из annulled (номера с нуля) —
// серые, как на экране (FR-RE-1). align — "left" или "right" для каждой колонки.
#let data-table(columns: (), head: (), rows: (), annulled: (), align: none) = {
  let al = if align == none { columns.map(_ => left) } else {
    align.map(a => if a == "right" { right } else { left })
  }
  table(
    columns: columns,
    align: (x, _) => al.at(x),
    fill: (_, y) => if y == 0 { luma(235) } else if annulled.contains(y - 1) { luma(225) },
    table.header(repeat: true, ..head.map(h => strong(h))),
    ..rows.enumerate().map(((i, r)) => r.map(c => {
      let content = cell(c)
      if annulled.contains(i) { text(fill: muted, content) } else { content }
    })).flatten(),
  )
}

// Пары «подпись — значение» в две колонки.
#let meta-grid(pairs) = if pairs.len() > 0 {
  grid(
    columns: (auto, 1fr), column-gutter: 10pt, row-gutter: 4pt,
    ..pairs.map(((k, v)) => (text(fill: muted, k), v)).flatten(),
  )
}

// sticky — заголовок раздела не остаётся внизу страницы без следующего за ним.
#let section(t) = block(above: 14pt, below: 6pt, sticky: true, text(11pt, weight: "bold", t))

// Страница отчёта: A4 (альбомная для широких таблиц), колонтитул с логином и временем
// выгрузки и номерами страниц, бледный водяной знак с логином, шапка с логотипом.
#let report(info, doc) = {
  set document(
    title: info.title,
    author: info.login,
    keywords: ("Выгрузил: " + info.login, info.exported_at),
  )
  set text(font: "DejaVu Sans", size: 9pt, lang: "ru")
  set page(
    paper: "a4",
    flipped: info.at("landscape", default: false),
    margin: (top: 1.7cm, bottom: 1.6cm, x: 1.4cm),
    // warning — метка о правильных ответах в файле (решение 125): на каждой странице.
    header: context {
      set text(7.5pt, fill: muted)
      let w = info.at("warning", default: none)
      if w != none { text(fill: rgb("#c62828"), weight: "bold", w); h(1fr) }
      if counter(page).get().first() > 1 { info.title }
    },
    footer: context {
      set text(7.5pt, fill: muted)
      [Выгрузил: #info.login, #info.exported_at]
      h(1fr)
      [Стр. #counter(page).display() из #counter(page).final().first()]
    },
    background: rotate(-35deg, text(60pt, fill: luma(238), info.login)),
  )
  set table(stroke: 0.5pt + luma(180), inset: (x: 4pt, y: 3.5pt))
  let logo = info.at("logo", default: none)
  let organizer = info.at("organizer", default: none)
  grid(
    columns: if logo != none { (auto, 1fr) } else { (1fr,) },
    column-gutter: 14pt, align: horizon,
    ..if logo != none { (image(logo, height: 1.5cm, fit: "contain"),) },
    {
      if organizer != none { text(8.5pt, fill: muted, organizer); linebreak() }
      let req = info.at("requisites", default: none)
      if req != none { text(7.5pt, fill: muted, req); linebreak() }
      text(15pt, weight: "bold", info.title)
    },
  )
  let w = info.at("warning", default: none)
  if w != none {
    v(6pt)
    block(fill: rgb("#fdecea"), stroke: 0.8pt + rgb("#c62828"), inset: 6pt, width: 100%,
      text(fill: rgb("#c62828"), weight: "bold", w))
  }
  v(8pt)
  meta-grid(info.at("meta", default: ()))
  v(10pt)
  doc
}

// Markdown, разобранный в Go (pdf.Markdown): куски строки и блоки.
#let spans(xs) = {
  for s in xs {
    let t = if s.at("c", default: false) { raw(s.t) } else { s.t }
    if s.at("b", default: false) { t = strong(t) }
    if s.at("i", default: false) { t = emph(t) }
    t
    if s.at("br", default: false) { linebreak() }
  }
}

#let md(blocks) = {
  for b in blocks {
    if b.kind == "p" { block(spans(b.spans)) }
    else if b.kind == "quote" {
      block(inset: (left: 8pt), stroke: (left: 2pt + luma(200)), spans(b.spans))
    }
    else if b.kind == "pre" { block(fill: luma(245), inset: 6pt, width: 100%, raw(b.text, block: true)) }
    else if b.kind == "ul" { list(..b.items.map(spans)) }
    else if b.kind == "ol" { enum(..b.items.map(spans)) }
  }
}
