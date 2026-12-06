import '@shared/tokens/tokens.css'
import './ui/ui.css'
import './styles.css'

import { QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { I18nProvider as AriaI18nProvider } from 'react-aria-components'
import { Router } from 'wouter'

import { createQueryClient } from '@shared/session'

import { App } from './App'
import { ADMIN_BASE, AriaRouter } from './AriaRouter'
import { I18nProvider } from './i18n'
import { Toaster } from './ui/Toaster'

const queryClient = createQueryClient()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        {/* Даты, числа и служебные подписи React Aria — по-русски (решение 54). */}
        <AriaI18nProvider locale="ru-RU">
          <Router base={ADMIN_BASE}>
            <AriaRouter>
              <App />
              <Toaster />
            </AriaRouter>
          </Router>
        </AriaI18nProvider>
      </I18nProvider>
    </QueryClientProvider>
  </StrictMode>,
)
