// Протокол проверки знаний по тестированию (FR-RE-5, решение 129): реквизиты организатора,
// клиент, проект, тестирование, версия ПО, учебная группа и даты — в шапке; таблица
// сотрудников по учебным группам; итоги и строки для подписей комиссии. Книжная A4.
#import "lib.typ": *
#let d = json("data.json")
#show: report.with(d.info)
#let b = d.body

#block(below: 10pt)[
  Протокол № #box(width: 2.5cm, repeat[\_]) #h(12pt) от «#box(width: 0.8cm, repeat[\_])» #box(width: 3cm, repeat[\_]) 20#box(width: 0.8cm, repeat[\_]) г.
]

#let cols = (0.5fr, 2.6fr, 2.4fr, 1.1fr, 1fr, 0.8fr, 1.5fr)
#let aligns = ("right", "left", "left", "left", "right", "right", "left")

#if b.groups.len() == 0 [
  #text(fill: muted)[Сотрудников по отбору нет.]
] else {
  for g in b.groups {
    if b.grouped { section(g.title + " (" + str(g.rows.len()) + ")") }
    data-table(columns: cols, head: b.head, rows: g.rows, annulled: g.annulled, align: aligns)
  }
}

#section[Итоги]
#meta-grid(b.totals)

// Подписи не отрываются друг от друга и от заголовка.
#block(breakable: false, above: 24pt)[
  #text(weight: "bold")[Комиссия]
  #v(4pt)
  #for s in b.signers {
    grid(
      columns: (4.8cm, 4cm, 1fr), column-gutter: 10pt, row-gutter: 3pt,
      s, line(length: 100%, stroke: 0.5pt), line(length: 100%, stroke: 0.5pt),
      [], align(center, text(7pt, fill: muted)[подпись]), align(center, text(7pt, fill: muted)[фамилия, инициалы]),
    )
    v(10pt)
  }
]
