import { useMutation } from '@tanstack/react-query'
import { FileTrigger } from 'react-aria-components'

import { api, isApiError, unwrap } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { ownerParam, type OwnerParam } from '../topics/topicsApi'

/** Столько картинок у вопроса принимает сервер (FR-IMG-1). */
const MAX_IMAGES = 10
const TYPES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']

const imageUrl = (id: number) => `/api/v1/images/${id}`

function uploadImage(owner: OwnerParam, file: File) {
  const form = new FormData()
  form.append('file', file)
  // openapi-fetch передаёт FormData как есть; в типе тела — поля формы.
  return unwrap(api.POST('/images', { params: { query: { owner } }, body: form as unknown as { file: string } }))
}

/** Картинка вопроса; по нажатию открывается в полном размере. */
function Thumbnail({ id, n }: { id: number; n: number }) {
  const { t } = useI18n()
  return (
    <a href={imageUrl(id)} target="_blank" rel="noreferrer" className="fs-image__link" title={t('question.imageOpen')}>
      <img src={imageUrl(id)} alt={t('question.image', { n })} className="fs-image__img" />
    </a>
  )
}

/** Картинки вопроса только для чтения. */
export function ImageList({ ids }: { ids: number[] }) {
  return (
    <ul className="fs-images">
      {ids.map((id, i) => (
        <li key={id} className="fs-image">
          <Thumbnail id={id} n={i + 1} />
        </li>
      ))}
    </ul>
  )
}

interface Failure {
  name: string
  text: string
}

/**
 * Картинки вопроса в форме: загрузка, порядок и снятие (FR-IMG-1, FR-IMG-3). Файл загружается
 * сразу, а к вопросу прикрепляется при сохранении. Тип и размер проверяет сервер (FR-IMG-4).
 */
export function ImagesInput({ ownerClientId, value, onChange, onBusy, error }: {
  ownerClientId: number | null
  value: number[]
  onChange: (ids: number[]) => void
  /** Пока файлы загружаются, форму не сохраняют: картинки в неё ещё не попали. */
  onBusy: (busy: boolean) => void
  error?: string
}) {
  const { t, tryT } = useI18n()

  const upload = useMutation({
    mutationFn: async (files: File[]) => {
      const ids = [...value]
      const failed: Failure[] = []
      for (const file of files) {
        if (ids.length >= MAX_IMAGES) {
          failed.push({ name: file.name, text: fieldText('too_many_images', tryT) })
          continue
        }
        try {
          const { id } = await uploadImage(ownerParam(ownerClientId), file)
          if (!ids.includes(id)) {
            ids.push(id)
            onChange([...ids])
          }
        } catch (err) {
          const code = isApiError(err, 'validation_failed') ? err.fields.file : undefined
          const max = isApiError(err) ? err.detailNumber('max_bytes') : undefined
          const mb = max === undefined ? '' : String(Math.round((max / 1048576) * 10) / 10).replace('.', ',')
          const px = (isApiError(err) ? err.detailNumber('max_side') : undefined) ?? ''
          failed.push({ name: file.name, text: code ? fieldText(code, tryT, { mb, px }) : errorText(err, tryT) })
        }
      }
      return failed
    },
    onMutate: () => onBusy(true),
    onSettled: () => onBusy(false),
  })

  const move = (from: number, to: number) => {
    const ids = [...value]
    ids.splice(to, 0, ...ids.splice(from, 1))
    onChange(ids)
  }

  return (
    <fieldset className="fs-options">
      <legend>{t('question.images')}</legend>
      {value.length > 0 && (
        <ul className="fs-images">
          {value.map((id, i) => (
            <li key={id} className="fs-image">
              <Thumbnail id={id} n={i + 1} />
              <div className="fs-image__actions">
                <Button size="sm" variant="quiet" aria-label={t('question.imageLeft', { n: i + 1 })} isDisabled={i === 0 || upload.isPending} onPress={() => move(i, i - 1)}>
                  ←
                </Button>
                <Button size="sm" variant="quiet" aria-label={t('question.imageRight', { n: i + 1 })} isDisabled={i === value.length - 1 || upload.isPending} onPress={() => move(i, i + 1)}>
                  →
                </Button>
                <Button size="sm" variant="quiet" aria-label={t('question.imageRemove', { n: i + 1 })} isDisabled={upload.isPending} onPress={() => onChange(value.filter((x) => x !== id))}>
                  ✕
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {error && <Alert tone="error" title={error} />}
      {upload.data?.map((f, i) => <Alert key={i} tone="error" title={t('question.imageFailed', { name: f.name, reason: f.text })} />)}
      <FileTrigger
        acceptedFileTypes={TYPES}
        allowsMultiple
        onSelect={(list) => {
          if (list) upload.mutate(Array.from(list))
        }}
      >
        <Button size="sm" loading={upload.isPending} isDisabled={value.length >= MAX_IMAGES}>
          {t('question.addImage')}
        </Button>
      </FileTrigger>
      <p className="ui-muted">{t('question.imagesHint')}</p>
    </fieldset>
  )
}
