// Списки выбора для формы вопроса: темы того же владельца, ПО и его версии.
import { useQuery } from '@tanstack/react-query'

import { api, unwrap } from '@shared/api'

import { useI18n } from '../../i18n'
import { buildTree } from '../topics/tree'
import { fetchTopicsTree, ownerParam, topicsTreeKey } from '../topics/topicsApi'

type Option = { value: string; label: string }

/**
 * Темы владельца деревом (FR-OWN-3: в тему другого владельца вопрос не переносится).
 * Архивные помечены: сервер не даст положить в них вопрос (FR-ARC-2).
 */
export function useTopicOptions(ownerClientId: number | null): Option[] {
  return useTopicTree(ownerClientId).options
}

/**
 * То же и признак, что у владельца нет ни одной темы (а не «ещё загружаются»). С hideArchived
 * архивные темы не предлагаются, как в форме импорта (FR-ARC-2).
 */
export function useTopicTree(ownerClientId: number | null, hideArchived = false): { options: Option[]; empty: boolean } {
  const { t } = useI18n()
  const owner = ownerParam(ownerClientId)
  const tree = useQuery({ queryKey: topicsTreeKey(owner), queryFn: () => fetchTopicsTree(owner) })
  const options = buildTree(tree.data?.items ?? [])
    .filter((r) => !hideArchived || (r.topic.is_active && !r.archivedByParent))
    .map((r) => ({
      value: String(r.topic.id),
      label: `${'· '.repeat(r.depth)}${r.topic.name}${!r.topic.is_active || r.archivedByParent ? ` (${t('question.inArchive')})` : ''}`,
    }))
  return { options, empty: tree.isSuccess && options.length === 0 }
}

/** ПО из справочника: действующее и уже выбранное в вопросе, даже если оно в архиве (FR-ARC-2). */
export function useSoftwareOptions(keepId: number | null): Option[] {
  const { t } = useI18n()
  const list = useQuery({
    queryKey: ['software', 'all'],
    queryFn: () => unwrap(api.GET('/software', { params: { query: { limit: 200 } } })),
  })
  return (list.data?.items ?? [])
    .filter((s) => s.is_active || s.id === keepId)
    .map((s) => ({ value: String(s.id), label: s.is_active ? s.short_name : `${s.short_name} (${t('question.inArchive')})` }))
}

/** Версии выбранного ПО: действующие и уже выбранные в вопросе. */
export function useVersionOptions(softwareId: string, keepIds: (number | null)[]): Option[] {
  const { t } = useI18n()
  const id = Number(softwareId)
  const card = useQuery({
    queryKey: ['software', id],
    queryFn: () => unwrap(api.GET('/software/{softwareId}', { params: { path: { softwareId: id } } })),
    enabled: softwareId !== '',
  })
  return (card.data?.versions ?? [])
    .filter((v) => v.is_active || keepIds.includes(v.id))
    .map((v) => ({ value: String(v.id), label: v.is_active ? v.label : `${v.label} (${t('question.inArchive')})` }))
}
