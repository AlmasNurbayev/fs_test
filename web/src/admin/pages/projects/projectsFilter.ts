// Фильтры списка проектов в адресе: ?client=&status=&q=.
import type { ClientChoice } from '../../components/ClientPicker'

export type ProjectsStatus = 'active' | 'archived'

export interface ProjectsFilter {
  client: ClientChoice
  /** undefined — все статусы. */
  status: ProjectsStatus | undefined
  q: string
}

/** По умолчанию — действующие проекты всех клиентов. */
export function parseProjectsFilter(search: string): ProjectsFilter {
  const p = new URLSearchParams(search)
  const client = Number(p.get('client'))
  const status = p.get('status')
  return {
    client: Number.isInteger(client) && client > 0 ? client : 'all',
    status: status === 'all' ? undefined : status === 'archived' ? 'archived' : 'active',
    q: p.get('q') ?? '',
  }
}

export function projectsHref({ client, status, q }: ProjectsFilter): string {
  const p = new URLSearchParams()
  if (client !== 'all') p.set('client', String(client))
  if (status !== 'active') p.set('status', status ?? 'all')
  if (q) p.set('q', q)
  const query = p.toString()
  return query ? `/projects?${query}` : '/projects'
}
