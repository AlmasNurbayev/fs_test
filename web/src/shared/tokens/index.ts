// Имена дизайн-токенов (CSS-переменные --fs-* из tokens.css): тест сверяет их с файлом, чтобы
// при задании значений (открытый вопрос 1) ни одна переменная не потерялась.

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
  'topbar-height',
  'radius-sm',
  'radius',
  'radius-lg',
  'shadow',
  'control-height',
] as const

export type TokenName = (typeof tokenNames)[number]
