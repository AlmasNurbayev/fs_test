import { useState } from 'react'
import { Cell, Column, Link as AriaLink, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useController, useWatch, type Control } from 'react-hook-form'

import type { TestPool } from '@shared/api'
import { fieldText } from '@shared/i18n/errors'
import type { TestForm } from '@shared/schemas'

import { TextField } from '../../form/fields'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Tag } from '../../ui/Card'
import { QuestionPicker } from './QuestionPicker'
import { addToList, listState, listTake } from './testForm'

/**
 * Набор конкретных вопросов (FR-T-9): сколько выдавать, что в наборе и какие вопросы не будут
 * выданы и почему. Подсчёт делает сервер.
 */
export function QuestionListEditor({ control, clientId, pool }: {
  control: Control<TestForm>
  clientId: number
  pool?: TestPool
}) {
  const { t, tryT } = useI18n()
  const [picking, setPicking] = useState(false)
  const { field, fieldState } = useController({ control, name: 'question_ids' })
  const [count, ru, kk] = useWatch({ control, name: ['list_count', 'lang_ru', 'lang_kk'] })
  const ids = field.value
  const take = listTake(count, ids.length)
  // Подсчёт может отставать от набора на один запрос: показываем только то, что в наборе.
  const rows = (pool?.questions ?? []).filter((q) => ids.includes(q.id))
  const checked = { ru, kk }

  return (
    <>
      <div className="fs-inline-fields">
        <TextField control={control} name="list_count" label={t('list.count')} hint={t('list.countHint')} />
      </div>
      <div className="fs-list-actions fs-filters">
        <Button onPress={() => setPicking(true)}>{t('list.add')}</Button>
        <strong>{t('list.size', { n: ids.length })}</strong>
      </div>
      {fieldState.error?.message && <p className="ui-field__error">{fieldText(fieldState.error.message, tryT)}</p>}
      {pool && ids.length > 0 && (
        <div className="fs-rule__pool">
          <span className="ui-muted">{t('test.available', { ru: pool.ru, kk: pool.kk })}</span>
          {take === ids.length && <span className="ui-muted">{t('list.everyone')}</span>}
          {(['ru', 'kk'] as const).map((lang) => {
            const state = listState(pool[lang], take, ids.length, pool.reserve_ratio)
            if (!checked[lang] || state === 'ok') return null
            const suffix = lang === 'ru' ? 'Ru' : 'Kk'
            return (
              <span key={lang} className={state === 'short' ? 'ui-field__error' : 'fs-warning'}>
                {t(`test.${state === 'short' ? 'short' : 'repeats'}${suffix}`, { have: pool[lang], needed: take })}
              </span>
            )
          })}
        </div>
      )}
      {ids.length > 0 && (
        <div className="ui-table-wrap">
          <Table aria-label={t('list.title')} className="ui-table">
            <TableHeader>
              <Column id="id">№</Column>
              <Column id="text" isRowHeader>
                {t('question.text')}
              </Column>
              <Column id="topic">{t('question.topic')}</Column>
              <Column id="status">{t('list.status')}</Column>
              <Column id="action">{t('clientQuestions.action')}</Column>
            </TableHeader>
            <TableBody
              items={rows}
              dependencies={[ru, kk, ids]}
              renderEmptyState={() => <div className="ui-table__empty">{t('common.loading')}</div>}
            >
              {(q) => (
                <Row id={q.id}>
                  <Cell>{q.id}</Cell>
                  <Cell>
                    <AriaLink href={`/questions/${q.id}`} className="ui-link fs-clamp">
                      {q.text ?? <span lang="kk">{q.text_kk}</span>}
                    </AriaLink>
                  </Cell>
                  <Cell>
                    {q.topic_name}
                    {q.owner_client_id !== null && <div className="ui-muted">{t('test.ofClient')}</div>}
                  </Cell>
                  <Cell>
                    {q.problem && <Tag tone="warning">{t(`list.problem.${q.problem}`)}</Tag>}
                    {ru && q.text === null && <Tag tone="warning">{t('list.noRu')}</Tag>}
                    {kk && q.text_kk === null && <Tag tone="warning">{t('list.noKk')}</Tag>}
                    {!q.problem && !(ru && q.text === null) && !(kk && q.text_kk === null) && (
                      <Tag tone="success">{t('list.ok')}</Tag>
                    )}
                  </Cell>
                  <Cell>
                    <Button
                      size="sm"
                      variant="quiet"
                      aria-label={t('list.removeOne', { id: q.id })}
                      onPress={() => field.onChange(ids.filter((id) => id !== q.id))}
                    >
                      {t('test.removeRule')}
                    </Button>
                  </Cell>
                </Row>
              )}
            </TableBody>
          </Table>
        </div>
      )}
      {picking && (
        <QuestionPicker
          clientId={clientId}
          inList={ids}
          onClose={() => setPicking(false)}
          onAdd={(added) => {
            field.onChange(addToList(ids, added))
            setPicking(false)
          }}
        />
      )}
    </>
  )
}
