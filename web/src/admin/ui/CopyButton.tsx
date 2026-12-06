import { useState } from 'react'

import { useI18n } from '../i18n'
import { Button } from './Button'

/** Копирует текст в буфер обмена; подпись меняется на «Скопировано». */
export function CopyButton({ text }: { text: string }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  return (
    <Button
      size="sm"
      onPress={() =>
        void navigator.clipboard.writeText(text).then(() => {
          setCopied(true)
          setTimeout(() => setCopied(false), 2000)
        })
      }
    >
      {t(copied ? 'common.copied' : 'common.copy')}
    </Button>
  )
}
