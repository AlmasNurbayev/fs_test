// Фильтры списка вопросов (FR-Q-5) живут в адресе страницы: после просмотра вопроса кнопка
// «Назад» возвращает тот же список.
import type { ApiPaths } from '@shared/api'

import { parseOwnerParam, type OwnerParam } from '../topics/topicsApi'

type ApiQuery = NonNullable<NonNullable<ApiPaths['/questions']['get']['parameters']>['query']>

export interface QuestionFilters {
  owner?: OwnerParam
  topic?: number
  subtopics: boolean
  type?: 'single' | 'multi'
  difficulty?: '0' | '1' | '2' | '3'
  active?: 'yes' | 'no'
  used?: 'yes' | 'no'
  image?: 'yes' | 'no'
  lang?: 'both' | 'ru' | 'kk'
  q: string
  /** Сначала новые — по умолчанию. */
  sort: 'id' | '-id'
  page: number
  size: number
}

export const defaultFilters: QuestionFilters = { subtopics: false, q: '', sort: '-id', page: 1, size: 50 }

const SIZES = [25, 50, 100, 200]

function oneOf<V extends string>(v: string | null, allowed: readonly V[]): V | undefined {
  return allowed.find((a) => a === v)
}

function positive(v: string | null): number | undefined {
  const n = Number(v)
  return Number.isInteger(n) && n > 0 ? n : undefined
}

/** Разбирает адрес; неизвестные и испорченные значения отбрасываются. */
export function parseFilters(search: string): QuestionFilters {
  const p = new URLSearchParams(search)
  const size = Number(p.get('size'))
  return {
    owner: parseOwnerParam(p.get('owner')),
    topic: positive(p.get('topic')),
    subtopics: p.get('subtopics') === '1',
    type: oneOf(p.get('type'), ['single', 'multi']),
    difficulty: oneOf(p.get('difficulty'), ['0', '1', '2', '3']),
    active: oneOf(p.get('active'), ['yes', 'no']),
    used: oneOf(p.get('used'), ['yes', 'no']),
    image: oneOf(p.get('image'), ['yes', 'no']),
    lang: oneOf(p.get('lang'), ['both', 'ru', 'kk']),
    q: (p.get('q') ?? '').slice(0, 200),
    sort: oneOf(p.get('sort'), ['id', '-id']) ?? defaultFilters.sort,
    page: positive(p.get('page')) ?? 1,
    size: SIZES.includes(size) ? size : defaultFilters.size,
  }
}

/** Строка запроса адреса: значения по умолчанию в неё не пишутся. */
export function filtersToSearch(f: QuestionFilters, extra: Record<string, string> = {}): string {
  const p = new URLSearchParams(extra)
  const values: Record<keyof QuestionFilters, string | undefined> = {
    owner: f.owner,
    topic: f.topic?.toString(),
    subtopics: f.subtopics ? '1' : undefined,
    type: f.type,
    difficulty: f.difficulty,
    active: f.active,
    used: f.used,
    image: f.image,
    lang: f.lang,
    q: f.q || undefined,
    sort: f.sort === defaultFilters.sort ? undefined : f.sort,
    page: f.page === 1 ? undefined : String(f.page),
    size: f.size === defaultFilters.size ? undefined : String(f.size),
  }
  for (const [name, value] of Object.entries(values)) if (value !== undefined) p.set(name, value)
  return p.toString()
}

/** Параметры GET /questions; fixedTopic — список внутри карточки темы. */
export function apiQuery(f: QuestionFilters, fixedTopic?: number): ApiQuery {
  const topic = fixedTopic ?? f.topic
  const yes = (v: 'yes' | 'no' | undefined) => (v === undefined ? undefined : v === 'yes')
  return {
    owner: fixedTopic === undefined ? f.owner : undefined,
    topic_id: topic,
    subtopics: topic !== undefined && f.subtopics ? true : undefined,
    type: f.type,
    difficulty: f.difficulty === undefined ? undefined : Number(f.difficulty),
    is_active: yes(f.active),
    used: yes(f.used),
    has_image: yes(f.image),
    languages: f.lang,
    q: f.q || undefined,
    sort: f.sort,
    limit: f.size,
    offset: (f.page - 1) * f.size,
  }
}
