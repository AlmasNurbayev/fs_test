// Темы для правил отбора: библиотека и клиент проекта (FR-OWN-2).
import { useQuery } from '@tanstack/react-query'

import type { Topic } from '@shared/api'

import { useI18n } from '../../i18n'
import { fetchTopicsTree, ownerParam, topicsTreeKey } from '../topics/topicsApi'
import { buildTree } from '../topics/tree'

export interface RuleTopic {
  value: string
  label: string
  /** Ни тема, ни темы выше не в архиве. */
  active: boolean
  /** Клиент-владелец; у библиотеки — null (FR-OWN-4: материал клиента помечается). */
  clientName: string | null
}

function useOwnerTopics(ownerClientId: number | null) {
  const owner = ownerParam(ownerClientId)
  return useQuery({ queryKey: topicsTreeKey(owner), queryFn: () => fetchTopicsTree(owner) })
}

export function useRuleTopics(clientId: number): RuleTopic[] {
  const { t } = useI18n()
  const library = useOwnerTopics(null)
  const client = useOwnerTopics(clientId)
  const options = (items: Topic[], prefix: string): RuleTopic[] =>
    buildTree(items).map((r) => {
      const active = r.topic.is_active && !r.archivedByParent
      return {
        value: String(r.topic.id),
        label: `${prefix}: ${'· '.repeat(r.depth)}${r.topic.name}${active ? '' : ` (${t('question.inArchive')})`}`,
        active,
        clientName: r.topic.owner_name,
      }
    })
  return [...options(library.data?.items ?? [], t('test.library')), ...options(client.data?.items ?? [], t('test.ofClient'))]
}
