// Нагрузочный тест прохождения (NFR-P-1…3): каждый виртуальный пользователь k6 — тестируемый,
// который открывает свою одноразовую ссылку, стартует попытку, по очереди получает вопросы
// (у одного из них картинка), отвечает с паузами, как человек, и завершает тестирование.
// Данные готовит test/load/prepare, запуск — task load (scripts/load.sh).
import { check, sleep } from 'k6'
import { SharedArray } from 'k6/data'
import http from 'k6/http'
import { Counter, Trend } from 'k6/metrics'

const api = `${__ENV.API}/api/v1`
const origin = __ENV.ORIGIN
const think = Number(__ENV.THINK ?? '3') // средняя пауза между действиями, с
const ramp = Number(__ENV.RAMP ?? '30') // за сколько секунд группа открывает ссылки
const data = JSON.parse(open('/data/data.json'))
const tokens = new SharedArray('tokens', () => data.tokens)

const startTime = new Trend('attempt_start', true)
const actionTime = new Trend('attempt_action', true)
const imageTime = new Trend('attempt_image', true)
const enterTime = new Trend('link_enter', true) // вход по ссылке: без порога в требованиях, для сведения
const finishTime = new Trend('attempt_finish', true) // завершение с подсчётом баллов и результат
const tooMany = new Counter('too_many_requests')

export const options = {
  scenarios: {
    examinees: { executor: 'per-vu-iterations', vus: tokens.length, iterations: 1, maxDuration: '30m' },
  },
  thresholds: {
    attempt_start: ['p(95)<500'], // NFR-P-3: старт со случайным отбором
    attempt_action: ['p(95)<200'], // NFR-P-2: выдать вопрос, сохранить ответ, пропустить
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
    too_many_requests: ['count==0'], // человеческий темп не упирается в FR-AC-10
  },
  summaryTrendStats: ['avg', 'med', 'p(95)', 'p(99)', 'max'],
}

const write = { headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'fetch', Origin: origin } }

function pause(seconds) {
  sleep(seconds * (0.5 + Math.random()))
}

function track(res, trend, name) {
  if (res.status === 429) tooMany.add(1)
  if (trend) trend.add(res.timings.duration)
  check(res, { [`${name}: 2xx`]: (r) => r.status >= 200 && r.status < 300 })
  return res
}

export default function () {
  sleep(Math.random() * ramp)
  const token = tokens[__VU - 1]
  track(http.post(`${api}/auth/link`, JSON.stringify({ token }), write), enterTime, 'вход по ссылке')
  const mine = track(http.get(`${api}/me/assignments`), enterTime, 'мои тестирования')
  const assignment = mine.json('items.0.id')
  pause(think)

  const started = track(http.post(`${api}/me/assignments/${assignment}/attempts`, JSON.stringify({ lang: 'ru' }), write), startTime, 'старт')
  const attempt = started.json('id')
  const total = started.json('questions.#')
  check(total, { 'вопросов в попытке столько, сколько в тестировании': (n) => n === data.questions })

  for (let position = 1; position <= total; position++) {
    const base = `${api}/me/attempts/${attempt}/questions/${position}`
    const q = track(http.post(`${base}/issue`, null, write), actionTime, 'выдача')
    for (const img of q.json('images') ?? []) {
      track(http.get(`${base}/images/${img.n}`), imageTime, 'картинка')
    }
    pause(think)
    const options = q.json('options') ?? []
    const keys = options.length ? [options[Math.floor(Math.random() * options.length)].key] : []
    track(http.put(`${base}/answer`, JSON.stringify({ keys, seq: position }), write), actionTime, 'ответ')
    pause(think / 3)
  }

  track(http.post(`${api}/me/attempts/${attempt}/finish`, null, write), finishTime, 'завершение')
  track(http.get(`${api}/me/attempts/${attempt}/result`), finishTime, 'результат')
}
