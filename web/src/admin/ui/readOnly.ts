import { createContext, useContext } from 'react'

/**
 * Только просмотр: поля и кнопки внутри недоступны, например у назначавшегося тестирования
 * (FR-T-14). Компоненты React Aria не учитывают `<fieldset disabled>`, поэтому обёртки полей и
 * кнопка читают этот контекст сами.
 */
export const ReadOnly = createContext(false)

export const useReadOnly = () => useContext(ReadOnly)
