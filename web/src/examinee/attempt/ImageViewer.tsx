import { useEffect, useRef, useState } from 'react'

import { useI18n } from '../i18n'

/** Картинка вопроса и её полноэкранный просмотр с увеличением (FR-IMG-7). */
export function QuestionImage({ src, n, width, height }: { src: string; n: number; width: number; height: number }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  return (
    <>
      <button
        type="button"
        ref={trigger}
        className="ui-image"
        onClick={() => setOpen(true)}
        aria-label={t('image.open', { n })}
        aria-haspopup="dialog"
      >
        <img src={src} width={width} height={height} alt={t('image.alt', { n })} />
      </button>
      {open && (
        <Viewer
          src={src}
          n={n}
          onClose={() => {
            setOpen(false)
            trigger.current?.focus()
          }}
        />
      )}
    </>
  )
}

const ZOOMS = [1, 1.5, 2, 3, 4]

function Viewer({ src, n, onClose }: { src: string; n: number; onClose: () => void }) {
  const { t } = useI18n()
  const [zoom, setZoom] = useState(0)
  const close = useRef<HTMLButtonElement>(null)
  // Родитель перерисовывается каждую секунду (таймер): без ref фокус возвращался бы на кнопку.
  const onCloseRef = useRef(onClose)
  useEffect(() => {
    onCloseRef.current = onClose
  })
  useEffect(() => {
    close.current?.focus()
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onCloseRef.current()
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])
  return (
    <dialog className="ui-viewer" open aria-label={t('image.alt', { n })}>
      <div className="ui-viewer__bar">
        <button type="button" className="ui-button ui-button--secondary" onClick={() => setZoom((z) => Math.max(z - 1, 0))} disabled={zoom === 0}>
          {t('image.zoomOut')}
        </button>
        <button
          type="button"
          className="ui-button ui-button--secondary"
          onClick={() => setZoom((z) => Math.min(z + 1, ZOOMS.length - 1))}
          disabled={zoom === ZOOMS.length - 1}
        >
          {t('image.zoomIn')}
        </button>
        <button type="button" ref={close} className="ui-button ui-button--primary ui-viewer__close" onClick={onClose}>
          {t('image.close')}
        </button>
      </div>
      <div className="ui-viewer__scroll">
        <img src={src} alt={t('image.alt', { n })} style={{ width: `${ZOOMS[zoom]! * 100}%` }} />
      </div>
    </dialog>
  )
}
