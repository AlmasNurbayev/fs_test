// Детализация попытки (FR-RP-3, FR-RE-1): вопросы в порядке выдачи, выбор тестируемого,
// баллы; правильные варианты и пояснения — только по выбору выгружающего (решение 125).
#import "lib.typ": *
#let d = json("data.json")
#show: report.with(d.info)

#if d.body.annulled != none {
  block(fill: luma(230), inset: 8pt, width: 100%, text(fill: rgb("#c62828"), weight: "bold", d.body.annulled))
}
#if not d.body.show_correct [
  #text(fill: muted)[Правильные ответы и пояснения в файл не включены.]
]

#for q in d.body.questions {
  block(above: 12pt, below: 4pt, breakable: true, width: 100%, stroke: (top: 0.5pt + luma(200)), inset: (top: 6pt))[
    #strong(q.title) #h(6pt)
    #let tags = text(8.5pt, fill: muted, q.tags)
    #if q.full == true { text(8.5pt, fill: rgb("#2e7d32"), q.tags) } else if q.full == false { text(8.5pt, fill: rgb("#c62828"), q.tags) } else { tags }
    #if q.fallback [ \ #text(8pt, fill: muted)[На языке попытки вопроса нет — показан текст на другом.] ]
    #md(q.text)
    #if q.images > 0 [ #text(8pt, fill: muted)[Картинок к вопросу: #q.images (в выгрузку не входят).] ]
    #list(..q.options.map(o => {
      let t = o.t
      if o.selected { t = t + " — выбран" }
      if o.correct { t = t + " — правильный" }
      if o.correct { text(fill: rgb("#2e7d32"), t) }
      else if o.selected { text(fill: rgb("#c62828"), t) }
      else { t }
    }))
    #if q.explanation != none [
      #text(8.5pt, fill: muted)[Пояснение]
      #md(q.explanation)
    ]
  ]
}
