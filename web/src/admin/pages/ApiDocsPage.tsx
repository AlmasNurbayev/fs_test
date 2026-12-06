import { useEffect, useRef, useState } from 'react'

import { CSRF_HEADER } from '@shared/api'

import { useI18n } from '../i18n'
import { Loading } from '../ui/Button'
import { Card } from '../ui/Card'

/**
 * Swagger UI для администратора (решение 51, NFR-M-1). Спецификацию отдаёт API
 * (GET /api/v1/openapi.yaml, право api.spec). Бандл Swagger UI грузится только здесь.
 * «Try it out» шлёт запросы с cookie текущей сессии и заголовком защиты от CSRF.
 */
export default function ApiDocsPage() {
  const { t } = useI18n()
  const ref = useRef<HTMLDivElement>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    void Promise.all([import('swagger-ui-dist/swagger-ui-es-bundle.js'), import('swagger-ui-dist/swagger-ui.css')]).then(
      ([mod]) => {
        if (cancelled || !ref.current) return
        mod.default({
          domNode: ref.current,
          url: '/api/v1/openapi.yaml',
          deepLinking: false,
          tryItOutEnabled: false,
          requestInterceptor: (req) => {
            req.headers[CSRF_HEADER] = 'swagger'
            return req
          },
          onComplete: () => setLoading(false),
        })
      },
    )
    return () => {
      cancelled = true
    }
  }, [])

  return (
    <Card title={t('apiDocs.title')}>
      {loading && <Loading label={t('common.loading')} />}
      <div ref={ref} className="fs-swagger" />
    </Card>
  )
}
