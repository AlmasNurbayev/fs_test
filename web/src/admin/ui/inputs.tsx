// Поля ввода на React Aria. Состояние и проверки — снаружи (React Hook Form + Zod, решение 49),
// поэтому validationBehavior="aria": браузер не проверяет поля сам, ошибку передаёт форма.
import { useId, useState, type ReactNode, type Ref } from 'react'
import {
  Button as AriaButton,
  Checkbox,
  CheckboxGroup,
  FieldError,
  Group,
  Input,
  Label,
  ListBox,
  ListBoxItem,
  Popover,
  Radio,
  RadioGroup,
  SearchField as AriaSearchField,
  Select as AriaSelect,
  SelectValue,
  Switch,
  Text,
  TextArea,
  TextField,
  type Key,
} from 'react-aria-components'

import { useI18n } from '../i18n'
import { useReadOnly } from './readOnly'

interface FieldBase {
  label: string
  hint?: ReactNode
  error?: string
  required?: boolean
}

function Caption({ label, required }: { label: string; required?: boolean }) {
  return (
    <Label className="ui-field__label">
      {label}
      {required && (
        <span className="ui-field__required" aria-hidden="true">
          {' '}*
        </span>
      )}
    </Label>
  )
}

function Help({ hint, error }: { hint?: ReactNode; error?: string }) {
  return (
    <>
      {hint && !error && (
        <Text slot="description" className="ui-field__hint">
          {hint}
        </Text>
      )}
      <FieldError className="ui-field__error">{error}</FieldError>
    </>
  )
}

export interface TextInputProps extends FieldBase {
  name: string
  value: string
  onChange: (v: string) => void
  onBlur?: () => void
  inputRef?: Ref<HTMLInputElement>
  autoComplete?: string
  type?: 'text' | 'email' | 'date' | 'datetime-local'
  /** id элемента <datalist> с подсказками. */
  list?: string
}

export function TextInput({ label, hint, error, required, name, value, onChange, onBlur, inputRef, autoComplete, type, list }: TextInputProps) {
  const readOnly = useReadOnly()
  return (
    <TextField
      isDisabled={readOnly}
      className="ui-field"
      name={name}
      value={value}
      onChange={onChange}
      onBlur={onBlur}
      isInvalid={!!error}
      isRequired={required}
      validationBehavior="aria"
      autoComplete={autoComplete}
      type={type}
    >
      <Caption label={label} required={required} />
      <Input ref={inputRef} className="ui-input" list={list} />
      <Help hint={hint} error={error} />
    </TextField>
  )
}

/** Многострочный текст, например список ФИО по строке на человека. */
export function TextAreaInput({ label, hint, error, required, name, value, onChange, onBlur, rows = 8 }: FieldBase & {
  name: string
  value: string
  onChange: (v: string) => void
  onBlur?: () => void
  rows?: number
}) {
  const readOnly = useReadOnly()
  return (
    <TextField
      isDisabled={readOnly}
      className="ui-field"
      name={name}
      value={value}
      onChange={onChange}
      onBlur={onBlur}
      isInvalid={!!error}
      isRequired={required}
      validationBehavior="aria"
    >
      <Caption label={label} required={required} />
      <TextArea className="ui-input ui-textarea" rows={rows} />
      <Help hint={hint} error={error} />
    </TextField>
  )
}

/** Пароль с кнопкой «показать». */
export function PasswordInput(props: Omit<TextInputProps, 'type' | 'autoComplete'> & {
  autoComplete: 'current-password' | 'new-password' | 'off'
}) {
  const { t } = useI18n()
  const [visible, setVisible] = useState(false)
  const { label, hint, error, required, name, value, onChange, onBlur, inputRef, autoComplete } = props
  return (
    <TextField
      className="ui-field"
      name={name}
      value={value}
      onChange={onChange}
      onBlur={onBlur}
      isInvalid={!!error}
      isRequired={required}
      validationBehavior="aria"
      autoComplete={autoComplete}
      type={visible ? 'text' : 'password'}
    >
      <Caption label={label} required={required} />
      <Group className="ui-input-group">
        <Input ref={inputRef} className="ui-input" />
        <AriaButton
          className="ui-input-group__button"
          aria-label={t(visible ? 'common.hidePassword' : 'common.showPassword')}
          aria-pressed={visible}
          onPress={() => setVisible((v) => !v)}
        >
          {t(visible ? 'common.hide' : 'common.show')}
        </AriaButton>
      </Group>
      <Help hint={hint} error={error} />
    </TextField>
  )
}

export function CheckboxGroupInput({ label, hint, error, required, value, onChange, options }: FieldBase & {
  value: string[]
  onChange: (v: string[]) => void
  options: { value: string; label: string; disabled?: boolean }[]
}) {
  const readOnly = useReadOnly()
  return (
    <CheckboxGroup
      isDisabled={readOnly}
      className="ui-field"
      value={value}
      onChange={onChange}
      isInvalid={!!error}
      isRequired={required}
      validationBehavior="aria"
    >
      <Caption label={label} required={required} />
      <div className="ui-checkbox-row">
        {options.map((o) => (
          <Checkbox key={o.value} value={o.value} isDisabled={o.disabled} className="ui-checkbox">
            <span className="ui-checkbox__box" aria-hidden="true" />
            {o.label}
          </Checkbox>
        ))}
      </div>
      <Help hint={hint} error={error} />
    </CheckboxGroup>
  )
}

/** Выбор одного из нескольких: варианты видны сразу, без раскрытия списка. */
export function RadioGroupInput({ label, hint, error, required, value, onChange, options }: FieldBase & {
  value: string
  onChange: (v: string) => void
  options: { value: string; label: string }[]
}) {
  const readOnly = useReadOnly()
  return (
    <RadioGroup
      isDisabled={readOnly}
      className="ui-field"
      value={value}
      onChange={onChange}
      isInvalid={!!error}
      isRequired={required}
      validationBehavior="aria"
    >
      <Caption label={label} required={required} />
      <div className="ui-checkbox-row">
        {options.map((o) => (
          <Radio key={o.value} value={o.value} className="ui-radio">
            <span className="ui-radio__dot" aria-hidden="true" />
            {o.label}
          </Radio>
        ))}
      </div>
      <Help hint={hint} error={error} />
    </RadioGroup>
  )
}

/** Длинный список (часовые пояса): системный список быстрее и ищет по набору с клавиатуры. */
export function NativeSelectInput({ label, value, onChange, options, error, required }: FieldBase & {
  value: string
  onChange: (v: string) => void
  options: string[]
}) {
  const readOnly = useReadOnly()
  const id = useId()
  return (
    <div className="ui-field">
      <label className="ui-field__label" htmlFor={id}>
        {label}
        {required && (
          <span className="ui-field__required" aria-hidden="true">
            {' '}*
          </span>
        )}
      </label>
      <select id={id} className="ui-input" disabled={readOnly} value={value} onChange={(e) => onChange(e.target.value)} aria-invalid={!!error}>
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
      {error && <div className="ui-field__error">{error}</div>}
    </div>
  )
}

export function SwitchInput({ label, hint, value, onChange, disabled }: {
  label: string
  hint?: ReactNode
  value: boolean
  onChange: (v: boolean) => void
  disabled?: boolean
}) {
  const readOnly = useReadOnly()
  return (
    <div className="ui-field">
      <Switch isSelected={value} onChange={onChange} isDisabled={readOnly || disabled} className="ui-switch">
        <span className="ui-switch__track" aria-hidden="true">
          <span className="ui-switch__thumb" />
        </span>
        {label}
      </Switch>
      {hint && <div className="ui-field__hint">{hint}</div>}
    </div>
  )
}

/**
 * Выбор одного значения. С allLabel первым идёт пустой вариант («все», «не задано»), без него
 * значение обязательно выбирается из списка.
 */
export function Select<V extends string>({ label, value, onChange, options, allLabel, error, required }: {
  label: string
  value: V | undefined
  onChange: (v: V | undefined) => void
  options: { value: V; label: string }[]
  allLabel?: string
  error?: string
  required?: boolean
}) {
  const readOnly = useReadOnly()
  const ALL = ''
  return (
    <AriaSelect
      isDisabled={readOnly}
      className="ui-select"
      value={value ?? (allLabel === undefined ? null : ALL)}
      onChange={(k: Key | null) => onChange(k === ALL || k === null ? undefined : (String(k) as V))}
      isInvalid={!!error}
      isRequired={required}
      validationBehavior="aria"
    >
      <Caption label={label} required={required} />
      <AriaButton className="ui-select__button">
        <SelectValue className="ui-select__value" />
        <span className="ui-select__chevron" aria-hidden="true" />
      </AriaButton>
      <FieldError className="ui-field__error">{error}</FieldError>
      <Popover className="ui-popover">
        <ListBox className="ui-listbox">
          {allLabel !== undefined && (
            <ListBoxItem id={ALL} className="ui-listbox__item">
              {allLabel}
            </ListBoxItem>
          )}
          {options.map((o) => (
            <ListBoxItem key={o.value} id={o.value} className="ui-listbox__item">
              {o.label}
            </ListBoxItem>
          ))}
        </ListBox>
      </Popover>
    </AriaSelect>
  )
}

export function CheckboxInput({ label, value, onChange, disabled }: {
  label: string
  value: boolean
  onChange: (v: boolean) => void
  disabled?: boolean
}) {
  const readOnly = useReadOnly()
  return (
    <Checkbox isSelected={value} onChange={onChange} isDisabled={readOnly || disabled} className="ui-checkbox">
      <span className="ui-checkbox__box" aria-hidden="true" />
      {label}
    </Checkbox>
  )
}

/** Поиск: запрос уходит по Enter, крестик очищает. */
export function SearchInput({ label, placeholder, defaultValue, onSubmit }: {
  label: string
  placeholder?: string
  defaultValue?: string
  onSubmit: (q: string) => void
}) {
  const readOnly = useReadOnly()
  const { t } = useI18n()
  return (
    <AriaSearchField isDisabled={readOnly} className="ui-search" defaultValue={defaultValue} onSubmit={(v) => onSubmit(v.trim())} onClear={() => onSubmit('')}>
      <Label className="ui-field__label">{label}</Label>
      <Group className="ui-input-group">
        <Input className="ui-input" placeholder={placeholder} />
        <AriaButton className="ui-input-group__button ui-search__clear" aria-label={t('common.clear')}>
          ✕
        </AriaButton>
      </Group>
    </AriaSearchField>
  )
}
