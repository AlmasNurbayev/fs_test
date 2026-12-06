import '@fs/shared/tokens.css'
import './styles.css'

import { QueryClientProvider } from '@tanstack/react-query'
import { App as AntApp, ConfigProvider } from 'antd'
import ruRU from 'antd/locale/ru_RU'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Router } from 'wouter'

import { createQueryClient } from '@fs/shared/session'

import { App } from './App'
import { I18nProvider } from './i18n'
import { themeFromTokens } from './theme'

const queryClient = createQueryClient()

// nonce для стилей Ant Design (CSP, NFR-S-4): nginx подставляет его в каждый ответ.
const nonce = document.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')?.nonce || undefined

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ConfigProvider locale={ruRU} theme={themeFromTokens()} csp={{ nonce }}>
      <AntApp>
        <QueryClientProvider client={queryClient}>
          <I18nProvider>
            <Router base="/admin">
              <App />
            </Router>
          </I18nProvider>
        </QueryClientProvider>
      </AntApp>
    </ConfigProvider>
  </StrictMode>,
)
