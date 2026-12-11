import { Checkbox } from 'react-aria-components'

/** Флажок отметки строки в таблице с выбором нескольких строк. */
export function SelectionMark({ label }: { label: string }) {
  return (
    <Checkbox slot="selection" className="ui-checkbox" aria-label={label}>
      <span className="ui-checkbox__box" aria-hidden="true" />
    </Checkbox>
  )
}
