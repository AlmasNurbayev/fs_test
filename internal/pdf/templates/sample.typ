// Образец оформления: проверка логотипа и реквизитов организатора (FR-RE-7).
#import "lib.typ": *
#let d = json("data.json")
#show: report.with(d.info)

#section("Реквизиты организатора")
#if d.body.requisites == none [
  #text(fill: muted)[Реквизиты не заданы.]
] else [
  #for line in d.body.requisites.split("\n") [#line \ ]
]

#section("Пример таблицы")
#data-table(
  columns: (2fr, 3fr, 1fr, 1fr, 1.2fr),
  head: ("ФИО", "Подразделение", "Баллы", "%", "Итог"),
  rows: d.body.rows,
  annulled: d.body.annulled,
  align: ("left", "left", "right", "right", "left"),
)
