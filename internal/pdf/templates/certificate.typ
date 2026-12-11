// Сертификат сотруднику, сдавшему тестирование (FR-RE-6, решение 130): логотип, название и
// реквизиты организатора, номер из реестра, ФИО, клиент, тестирование, версия ПО, дата и
// результат; строка для подписи. Одна страница A4 альбомной ориентации. Недействительный
// (после аннулирования) — с красной пометкой вверху и крупной надписью поперёк страницы.
// Водяного знака с логином нет: сертификат вручают сотруднику; кто выгрузил — в колонтитуле.
#import "lib.typ": muted
#let d = json("data.json")
#let info = d.info
#let b = d.body
#let red = rgb("#c62828")
#let accent = rgb("#1f4e8c")

#set document(title: info.title + " № " + b.number, author: info.login,
  keywords: ("Выгрузил: " + info.login, info.exported_at))
#set text(font: "DejaVu Sans", size: 11pt, lang: "ru")
#set page(
  paper: "a4", flipped: true,
  margin: (top: 1.4cm, bottom: 1.4cm, x: 1.8cm),
  footer: context {
    set text(7pt, fill: muted)
    [Выгрузил: #info.login, #info.exported_at]
    h(1fr)
    [Сертификат № #b.number]
  },
  background: {
    // Рамка по полю страницы.
    place(center + horizon, rect(width: 100% - 1cm, height: 100% - 1cm, stroke: 1.5pt + accent))
    place(center + horizon, rect(width: 100% - 1.35cm, height: 100% - 1.35cm, stroke: 0.4pt + accent))
    if b.revoked {
      place(center + horizon, rotate(-25deg, text(64pt, weight: "bold", fill: red.transparentize(78%), "НЕДЕЙСТВИТЕЛЕН")))
    }
  },
)

// Шапка: логотип, организатор и реквизиты.
#let logo = info.at("logo", default: none)
#let organizer = info.at("organizer", default: none)
#let req = info.at("requisites", default: none)
#grid(
  columns: if logo != none { (auto, 1fr) } else { (1fr,) },
  column-gutter: 14pt, align: horizon,
  ..if logo != none { (image(logo, height: 1.6cm, fit: "contain"),) },
  {
    if organizer != none { text(10pt, weight: "bold", organizer); linebreak() }
    if req != none { text(7.5pt, fill: muted, req) }
  },
)

#let w = info.at("warning", default: none)
#if w != none {
  v(6pt)
  block(fill: rgb("#fdecea"), stroke: 0.8pt + red, inset: 6pt, width: 100%,
    align(center, text(fill: red, weight: "bold", w)))
}

#v(1fr)
#align(center)[
  #text(30pt, weight: "bold", fill: accent, tracking: 3pt, upper(info.title))
  #v(2pt)
  #text(12pt, fill: muted)[№ #b.number]
  #v(16pt)
  #text(11pt)[Настоящий сертификат выдан]
  #v(8pt)
  #text(22pt, weight: "bold", b.full_name)
  #if b.job != "" { v(2pt); text(10pt, fill: muted, b.job) }
  #v(2pt)
  #text(11pt, b.client)
  #v(12pt)
  #text(11pt)[в подтверждение успешного прохождения проверки знаний по тестированию]
  #v(6pt)
  #text(15pt, weight: "bold")[«#b.test»]
]
#v(14pt)
// Версия ПО — только если она задана в тестировании.
#let facts = (("Версия ПО", b.version), ("Дата проверки", b.date), ("Результат", b.result)).filter(((_, v)) => v != "")
#align(center, grid(
  columns: facts.len(), column-gutter: 36pt, row-gutter: 4pt, align: center,
  ..facts.map(((k, _)) => text(9pt, fill: muted, k)),
  ..facts.map(((_, v)) => v),
))
#v(1fr)

// Подпись и дата выдачи — не отрываются от страницы.
#block(breakable: false, grid(
  columns: (1fr, 5cm, 5cm), column-gutter: 14pt, row-gutter: 3pt, align: (left + bottom, center, center),
  text(10pt)[Дата выдачи: #b.issued], line(length: 100%, stroke: 0.5pt), line(length: 100%, stroke: 0.5pt),
  [], text(7pt, fill: muted)[подпись], text(7pt, fill: muted)[фамилия, инициалы],
))
