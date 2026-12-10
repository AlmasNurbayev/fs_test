// Персональный отчёт (FR-RP-1, FR-RE-1): назначения сотрудника и попытки по ним.
#import "lib.typ": *
#let d = json("data.json")
#show: report.with(d.info)

#if d.body.items.len() == 0 [
  #text(fill: muted)[Назначений за период нет.]
]
#for it in d.body.items {
  block(breakable: false, above: 14pt, below: 4pt)[
    #text(11pt, weight: "bold", it.title) #h(6pt) #text(fill: muted)[— #it.status]
    #v(-4pt)
    #text(8.5pt, fill: muted, it.line)
  ]
  if it.rows.len() == 0 {
    text(fill: muted)[Попыток нет.]
  } else {
    data-table(
      columns: (1.1fr, 1.7fr, 0.9fr, 1.5fr, 2.8fr),
      head: ("Попытка", "Начата", "Затрачено", "Результат", "Итог"),
      rows: it.rows,
      annulled: it.annulled,
    )
  }
}
