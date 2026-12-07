// Форма вопроса банка (FR-Q-1…4, FR-Q-11): значения формы и тело запроса.
import type { Question, QuestionBody } from '@shared/api'
import { textOrNull, type QuestionForm } from '@shared/schemas'

/** Поля формы, куда раскладываются ошибки сервера; ошибка списка вариантов показывается отдельно. */
export const QUESTION_FIELDS = [
  'topic_id',
  'type',
  'text',
  'weight',
  'difficulty',
  'explanation',
  'text_kk',
  'explanation_kk',
  'software_id',
  'version_from_id',
  'version_to_id',
  'image_ids',
] as const

const str = (v: number | null) => (v === null ? '' : String(v))
const num = (v: string) => (v === '' ? null : Number(v))

export function emptyQuestion(topicId: number): QuestionForm {
  return {
    topic_id: String(topicId),
    type: 'single',
    text: '',
    weight: '1',
    difficulty: '',
    explanation: '',
    text_kk: '',
    explanation_kk: '',
    software_id: '',
    version_from_id: '',
    version_to_id: '',
    is_active: true,
    options: [
      { text: '', text_kk: '', is_correct: false },
      { text: '', text_kk: '', is_correct: false },
    ],
    image_ids: [],
  }
}

export function questionToForm(q: Question): QuestionForm {
  return {
    topic_id: String(q.topic_id),
    type: q.type,
    text: q.text ?? '',
    weight: String(q.weight).replace('.', ','),
    difficulty: str(q.difficulty) as QuestionForm['difficulty'],
    explanation: q.explanation ?? '',
    text_kk: q.text_kk ?? '',
    explanation_kk: q.explanation_kk ?? '',
    software_id: str(q.software_id),
    version_from_id: str(q.version_from_id),
    version_to_id: str(q.version_to_id),
    is_active: q.is_active,
    options: q.options.map((o) => ({ text: o.text ?? '', text_kk: o.text_kk ?? '', is_correct: o.is_correct })),
    image_ids: q.images.map((i) => i.id),
  }
}

export function questionBody(v: QuestionForm): QuestionBody {
  const software = num(v.software_id)
  return {
    topic_id: Number(v.topic_id),
    type: v.type,
    text: textOrNull(v.text),
    weight: Number(v.weight.replace(',', '.')),
    difficulty: num(v.difficulty),
    explanation: textOrNull(v.explanation),
    text_kk: textOrNull(v.text_kk),
    explanation_kk: textOrNull(v.explanation_kk),
    software_id: software,
    version_from_id: software === null ? null : num(v.version_from_id),
    version_to_id: software === null ? null : num(v.version_to_id),
    is_active: v.is_active,
    options: v.options.map((o) => ({ ...o, text: textOrNull(o.text), text_kk: textOrNull(o.text_kk) })),
    image_ids: v.image_ids,
  }
}

/** «ЗУП 3.1 – 3.2», «ЗУП с 3.1» или null, если вопрос не привязан к ПО. */
export function versionRange(q: { software_short_name: string | null; version_from: string | null; version_to: string | null }): string | null {
  if (q.software_short_name === null) return null
  return q.version_to === null
    ? `${q.software_short_name} с ${q.version_from}`
    : `${q.software_short_name} ${q.version_from} – ${q.version_to}`
}
