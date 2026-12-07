// Вкладки на React Aria Components (клавиатура и роли — из библиотеки).
import type { ReactNode } from 'react'
import { Tab, TabList, TabPanel, Tabs as AriaTabs } from 'react-aria-components'

/**
 * Все панели смонтированы сразу (`shouldForceMount`), неактивные скрыты стилями:
 * несохранённые правки формы не теряются при переключении вкладок.
 */
export function Tabs({ label, items, defaultId }: {
  label: string
  /** Вкладка, открытая сначала; без неё — первая. */
  defaultId?: string
  items: { id: string; title: string; content: ReactNode }[]
}) {
  return (
    <AriaTabs className="ui-tabs" defaultSelectedKey={defaultId}>
      <TabList aria-label={label} className="ui-tabs__list">
        {items.map((i) => (
          <Tab key={i.id} id={i.id} className="ui-tabs__tab">
            {i.title}
          </Tab>
        ))}
      </TabList>
      {items.map((i) => (
        <TabPanel key={i.id} id={i.id} className="ui-tabs__panel" shouldForceMount>
          {i.content}
        </TabPanel>
      ))}
    </AriaTabs>
  )
}
