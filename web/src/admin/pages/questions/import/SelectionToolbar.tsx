import type { ReactNode } from 'react'
import { Button, OverlayArrow, Tooltip, TooltipTrigger } from 'react-aria-components'

import { useI18n } from '../../../i18n'

// Значки как в списках 1С: отметить всё, снять отметки.
const ICONS = {
  all: (
    <>
      <rect x="3" y="3" width="14" height="14" rx="2" />
      <path d="M6.5 10.5l2.5 2.5 4.5-5" />
    </>
  ),
  none: <rect x="3" y="3" width="14" height="14" rx="2" />,
} satisfies Record<string, ReactNode>

function IconButton({ icon, label, onPress }: { icon: keyof typeof ICONS; label: string; onPress: () => void }) {
  return (
    <TooltipTrigger delay={300}>
      <Button className="ui-button ui-button--secondary ui-button--sm ui-icon-button" aria-label={label} onPress={onPress}>
        <svg viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          {ICONS[icon]}
        </svg>
      </Button>
      <Tooltip className="ui-tooltip" offset={6}>
        <OverlayArrow className="ui-tooltip__arrow" />
        {label}
      </Tooltip>
    </TooltipTrigger>
  )
}

/** Маленькие кнопки над таблицей строк: «Выделить все», «Снять выделение». */
export function SelectionToolbar({ onAll, onNone }: { onAll: () => void; onNone: () => void }) {
  const { t } = useI18n()
  return (
    <div className="fs-import-selection">
      <IconButton icon="all" label={t('import.selectAll')} onPress={onAll} />
      <IconButton icon="none" label={t('import.selectNone')} onPress={onNone} />
    </div>
  )
}
