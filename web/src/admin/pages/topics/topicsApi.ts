// Запросы тем: владелец в параметре owner — `org` или `client:{id}` (FR-PT-2).
import { api, unwrap } from '@shared/api'

export type OwnerParam = 'org' | `client:${number}`

export function ownerParam(clientId: number | null): OwnerParam {
  return clientId === null ? 'org' : `client:${clientId}`
}

export function parseOwnerParam(v: string | null): OwnerParam | undefined {
  if (v === 'org') return 'org'
  const m = /^client:([1-9]\d*)$/.exec(v ?? '')
  return m ? `client:${Number(m[1])}` : undefined
}

/** Ключ кеша дерева тем владельца. */
export function topicsTreeKey(owner: OwnerParam, softwareId?: number) {
  return ['topics', 'tree', owner, softwareId ?? null] as const
}

export function fetchTopicsTree(owner: OwnerParam, softwareId?: number) {
  return unwrap(api.GET('/topics', { params: { query: { owner, software_id: softwareId } } }))
}
