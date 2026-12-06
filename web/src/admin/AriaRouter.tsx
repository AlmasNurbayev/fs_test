import type { ReactNode } from 'react'
import { RouterProvider } from 'react-aria-components'
import { useLocation } from 'wouter'

/** Адрес админки; маршруты wouter — относительно него. */
export const ADMIN_BASE = '/admin'

/** Ссылки компонентов React Aria (строки таблиц с href) идут через роутер wouter. */
export function AriaRouter({ children }: { children: ReactNode }) {
  const [, navigate] = useLocation()
  return (
    <RouterProvider navigate={(to) => navigate(to)} useHref={(to) => ADMIN_BASE + to}>
      {children}
    </RouterProvider>
  )
}
