// Модальное окно и подтверждение действия на React Aria: фокус удерживается внутри,
// Esc закрывает, фокус возвращается на кнопку, открывшую окно.
import type { ReactNode } from 'react'
import { Dialog, DialogTrigger, Heading, Modal as AriaModal, ModalOverlay, Popover } from 'react-aria-components'

import { useI18n } from '../i18n'
import { Button, type ButtonVariant } from './Button'

export function Modal({ isOpen, onClose, title, footer, wide, children }: {
  /** Широкое окно — для таблиц. */
  wide?: boolean
  isOpen: boolean
  onClose: () => void
  title: string
  footer?: ReactNode
  children: ReactNode
}) {
  return (
    <ModalOverlay className="ui-modal-overlay" isOpen={isOpen} onOpenChange={(open) => !open && onClose()} isDismissable>
      <AriaModal className={wide ? 'ui-modal ui-modal--wide' : 'ui-modal'}>
        <Dialog className="ui-dialog">
          <Heading slot="title" className="ui-dialog__title">
            {title}
          </Heading>
          <div className="ui-dialog__body">{children}</div>
          {footer && <div className="ui-dialog__footer">{footer}</div>}
        </Dialog>
      </AriaModal>
    </ModalOverlay>
  )
}

/** Кнопка с подтверждением во всплывающем окне: «Вопрос? — Нет / Да». */
export function ConfirmButton({ question, onConfirm, children, variant = 'danger', size, loading, disabled }: {
  question: string
  onConfirm: () => void
  children: ReactNode
  variant?: ButtonVariant
  size?: 'md' | 'sm'
  loading?: boolean
  disabled?: boolean
}) {
  const { t } = useI18n()
  return (
    <DialogTrigger>
      <Button variant={variant} size={size} loading={loading} isDisabled={disabled}>
        {children}
      </Button>
      <Popover className="ui-popover" placement="bottom end">
        <Dialog className="ui-confirm" role="alertdialog">
          {({ close }) => (
            <>
              <Heading slot="title" className="ui-confirm__question">
                {question}
              </Heading>
              <div className="ui-confirm__actions">
                <Button size="sm" onPress={close}>
                  {t('common.no')}
                </Button>
                <Button
                  size="sm"
                  variant={variant === 'danger' ? 'danger' : 'primary'}
                  onPress={() => {
                    close()
                    onConfirm()
                  }}
                >
                  {t('common.yes')}
                </Button>
              </div>
            </>
          )}
        </Dialog>
      </Popover>
    </DialogTrigger>
  )
}
