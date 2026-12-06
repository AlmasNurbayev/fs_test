import '@shared/tokens/tokens.css'
import './styles.css'

import { QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Router } from 'wouter'

import { createQueryClient } from '@shared/session'

import { App } from './App'
import { I18nProvider, savedLang } from './i18n'

const queryClient = createQueryClient()

const lang = savedLang()
document.documentElement.lang = lang

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <I18nProvider initial={lang}>
        <Router>
          <App />
        </Router>
      </I18nProvider>
    </QueryClientProvider>
  </StrictMode>,
)
