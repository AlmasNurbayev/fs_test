import { render } from '@testing-library/react'
import { expect, it } from 'vitest'

import { Markdown } from './Markdown'

it('оставляет оформление, а HTML, ссылки и картинки не исполняет (NFR-S-4)', () => {
  const { container } = render(
    <Markdown text={'**Жирный** и `код`\n\n<img src=x onerror=alert(1)> <script>alert(2)</script>\n\n[ссылка](javascript:alert(3)) ![картинка](https://example.com/a.png)'} />,
  )
  expect(container.querySelector('strong')?.textContent).toBe('Жирный')
  expect(container.querySelector('code')?.textContent).toBe('код')
  expect(container.querySelector('img, script, a')).toBeNull()
  expect(container.textContent).toContain('<script>')
  expect(container.textContent).toContain('ссылка')
})
