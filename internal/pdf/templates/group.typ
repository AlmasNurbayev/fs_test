// Отчёт по проекту и результаты тестирования (FR-RJ-1, FR-RJ-2, FR-RJ-5, FR-RJ-7, FR-RE-1):
// сводка, таблица тестируемых и — с правом на неё — аналитика вопросов. Альбомная A4.
#import "lib.typ": *
#let d = json("data.json")
#show: report.with(d.info)
#let b = d.body

#section[Сводка]
#if b.summary.len() == 0 [
  #text(fill: muted)[За период назначений нет.]
] else {
  data-table(
    columns: (2.6fr, 1fr, 0.9fr, 1.1fr, 0.8fr, 1.4fr, 1fr, 1fr, 2.1fr),
    head: b.summary_head,
    rows: b.summary,
    align: ("left", "right", "right", "right", "right", "right", "right", "right", "left"),
  )
  text(7.5pt, fill: muted, b.hint)
}

#section(b.rows_title)
#if b.rows.len() == 0 [
  #text(fill: muted)[Тестируемых по отбору нет.]
] else {
  data-table(columns: b.rows_columns.map(c => c * 1fr), head: b.rows_head, rows: b.rows)
}

#if b.questions != none {
  section[Аналитика вопросов]
  text(7.5pt, fill: muted, b.questions.hint)
  if b.questions.items.len() == 0 {
    linebreak()
    text(fill: muted)[Завершённых попыток за период нет.]
  } else {
    table(
      columns: (6fr, 1fr, 1fr, 1fr, 1fr, 1.1fr),
      align: (x, _) => if x == 0 { left } else { right },
      fill: (_, y) => if y == 0 { luma(235) },
      table.header(repeat: true, ..("Вопрос и варианты", "Выдан", "Верно", "Частично", "Без ответа", "Баллы, %").map(strong)),
      // Вопрос с вариантами не разрывается между страницами.
      ..b.questions.items.map(q => (
        table.cell(breakable: false)[
          #md(q.text)
          #list(..q.options.map(o => if o.correct { text(fill: rgb("#2e7d32"), weight: "bold", o.t) } else { o.t }))
        ],
        ..q.nums,
      )).flatten(),
    )
  }
}
