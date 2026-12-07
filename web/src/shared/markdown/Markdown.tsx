// Безопасный вывод Markdown (FR-Q-6, NFR-S-4, инвариант 6 в README). Разрешено только
// оформление текста: ссылки превращаются в обычный текст, картинки из разметки не грузятся,
// произвольный HTML react-markdown выводит как текст (skipHtml не включаем — иначе «<Отпуск>»
// молча пропал бы из вопроса).
import ReactMarkdown from 'react-markdown'

import './markdown.css'

const ALLOWED = ['p', 'br', 'strong', 'em', 'code', 'pre', 'ul', 'ol', 'li', 'blockquote']

export function Markdown({ text }: { text: string }) {
  return (
    <div className="fs-markdown">
      <ReactMarkdown allowedElements={ALLOWED} unwrapDisallowed>
        {text}
      </ReactMarkdown>
    </div>
  )
}
