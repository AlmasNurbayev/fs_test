import { useId } from 'react'

import type { IssuedQuestion, Lang } from '@shared/api'
import { Markdown } from '@shared/markdown/Markdown'

import { useI18n } from '../i18n'
import { QuestionImage } from './ImageViewer'

/** Вопрос: текст, картинки и варианты — на языке попытки, а не интерфейса (FR-LANG-6). */
export function QuestionBody({
  q,
  lang,
  selected,
  imageUrl,
  onChange,
}: {
  q: IssuedQuestion
  lang: Lang
  selected: string[]
  imageUrl: (n: number) => string
  onChange: (keys: string[]) => void
}) {
  const { t } = useI18n()
  const name = useId()
  const multi = q.type === 'multi'
  const toggle = (key: string) =>
    onChange(multi ? (selected.includes(key) ? selected.filter((k) => k !== key) : [...selected, key]) : [key])
  return (
    <fieldset className="ui-question" lang={lang}>
      <legend className="ui-visually-hidden">{t('attempt.question', { n: q.position })}</legend>
      <Markdown text={q.text} />
      {q.images.length > 0 && (
        <div className="ui-question__images">
          {q.images.map((img) => (
            <QuestionImage key={img.n} src={imageUrl(img.n)} n={img.n} width={img.width} height={img.height} />
          ))}
        </div>
      )}
      <p className="ui-muted ui-small">{t(multi ? 'attempt.multi' : 'attempt.single')}</p>
      <div className="ui-options">
        {q.options.map((o) => (
          <label key={o.key} className={selected.includes(o.key) ? 'ui-option ui-option--on' : 'ui-option'}>
            <input
              type={multi ? 'checkbox' : 'radio'}
              name={name}
              checked={selected.includes(o.key)}
              onChange={() => toggle(o.key)}
            />
            <span>{o.text}</span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}
