import { useI18n } from '../i18n'

/**
 * Ссылка на свой сертификат в PDF (FR-RE-6): сервер отдаёт только действующий сертификат и
 * только когда результат тестируемому показывается (решение 130). Сертификат — на русском.
 */
export function CertificateLink({ certificate }: { certificate: { id: number; number: string } }) {
  const { t } = useI18n()
  return (
    <a className="ui-button ui-button--secondary" href={`/api/v1/me/certificates/${certificate.id}/pdf`} download>
      {t('myResults.certificate', { number: certificate.number })}
    </a>
  )
}
