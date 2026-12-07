/** Казахское название темы рядом с русским, если задано (решение 80). */
export function NameKk({ name }: { name: string | null }) {
  if (!name) return null
  return (
    <span className="ui-muted" lang="kk">
      {name}
    </span>
  )
}
