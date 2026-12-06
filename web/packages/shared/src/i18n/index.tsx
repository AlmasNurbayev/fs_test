// Лёгкая i18n с типизированными ключами (NFR-U-1, FR-LANG-8): словарь — плоский объект
// «ключ → текст», подстановки — {name}. Ключи берутся из базового словаря (русского),
// остальные словари обязаны содержать те же ключи — это проверяет TypeScript.
import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'

export type Dict = Record<string, string>
export type Vars = Record<string, string | number>

export function interpolate(text: string, vars?: Vars): string {
  if (!vars) return text
  return text.replace(/\{(\w+)\}/g, (m, name: string) => (name in vars ? String(vars[name]) : m))
}

export interface I18n<K extends string, L extends string> {
  lang: L
  setLang: (lang: L) => void
  t: (key: K, vars?: Vars) => string
  /** Текст по ключу, известному только во время выполнения (например, код ошибки API). */
  tryT: (key: string, vars?: Vars) => string | undefined
}

export function createI18n<L extends string, D extends Dict>(dicts: Record<L, D>, fallback: NoInfer<L>) {
  type K = keyof D & string
  const Ctx = createContext<I18n<K, L> | null>(null)

  function lookup(lang: L, key: string): string | undefined {
    return dicts[lang]?.[key] ?? dicts[fallback][key]
  }

  function I18nProvider({ initial, onChange, children }: { initial?: L; onChange?: (lang: L) => void; children: ReactNode }) {
    const [lang, setLangState] = useState<L>(initial ?? fallback)
    const setLang = useCallback(
      (l: L) => {
        setLangState(l)
        onChange?.(l)
      },
      [onChange],
    )
    const value = useMemo<I18n<K, L>>(
      () => ({
        lang,
        setLang,
        t: (key, vars) => interpolate(lookup(lang, key) ?? key, vars),
        tryT: (key, vars) => {
          const s = lookup(lang, key)
          return s === undefined ? undefined : interpolate(s, vars)
        },
      }),
      [lang, setLang],
    )
    return <Ctx.Provider value={value}>{children}</Ctx.Provider>
  }

  function useI18n(): I18n<K, L> {
    const v = useContext(Ctx)
    if (!v) throw new Error('useI18n вне I18nProvider')
    return v
  }

  return { I18nProvider, useI18n }
}
