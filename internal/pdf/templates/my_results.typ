// Свои результаты тестируемого (FR-RP-4): в объёме настроек показа результата (FR-T-10).
#import "lib.typ": *
#let d = json("data.json")
#show: report.with(d.info)

#if d.body.rows.len() == 0 [
  #text(fill: muted)[Завершённых попыток нет.]
] else {
  data-table(
    columns: (2.6fr, 0.8fr, 1.7fr, 1.6fr, 1.6fr),
    head: ("Тестирование", "Попытка", "Завершена", "Результат", "Итог"),
    rows: d.body.rows,
    annulled: d.body.annulled,
    align: ("left", "right", "left", "left", "left"),
  )
}
