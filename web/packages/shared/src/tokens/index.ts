// Имена дизайн-токенов (CSS-переменные из tokens.css) и чтение их значений во время выполнения.

export const tokenNames = [
  'color-primary',
  'color-success',
  'color-warning',
  'color-danger',
  'color-info',
  'color-text',
  'color-text-secondary',
  'color-bg',
  'color-surface',
  'color-border',
  'color-annulled-bg',
  'font-family',
  'font-size',
  'font-size-lg',
  'font-size-xl',
  'line-height',
  'space-xs',
  'space-sm',
  'space-md',
  'space-lg',
  'space-xl',
  'radius-sm',
  'radius',
  'radius-lg',
  'shadow',
  'control-height',
] as const

export type TokenName = (typeof tokenNames)[number]
export type Tokens = Record<TokenName, string>

/** Значения токенов из CSS: tokens.css должен быть уже подключён. */
export function readTokens(el: Element = document.documentElement): Tokens {
  const style = getComputedStyle(el)
  const out = {} as Tokens
  for (const name of tokenNames) {
    out[name] = style.getPropertyValue(`--fs-${name}`).trim()
  }
  return out
}

/** "14px" → 14; пустое или неверное значение → fallback. */
export function px(value: string, fallback: number): number {
  const n = Number.parseFloat(value)
  return Number.isFinite(n) ? n : fallback
}
