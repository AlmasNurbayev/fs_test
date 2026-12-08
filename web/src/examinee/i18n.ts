// Тексты интерфейса тестируемого — русский и казахский (FR-LANG-8, NFR-U-1).
// Казахский словарь обязан содержать все ключи русского — это проверяет TypeScript.
import { errorsKk, errorsRu } from '@shared/i18n/errors'
import { createI18n } from '@shared/i18n'

const ru = {
  ...errorsRu,
  'app.title': 'Тестирование знаний',
  'lang.label': 'Язык',
  'lang.ru': 'РУС',
  'lang.kk': 'ҚАЗ',
  'login.title': 'Вход для тестирования',
  'login.login': 'Логин',
  'login.password': 'Пароль',
  'login.submit': 'Войти',
  'login.linkHint': 'Если вам прислали ссылку на тестирование, откройте её — вводить логин не нужно.',
  'nav.logout': 'Выйти',
  'password.title': 'Смена пароля',
  'password.forcedHint': 'Пароль выдан вам при регистрации. Чтобы продолжить, придумайте свой.',
  'password.current': 'Текущий пароль',
  'password.new': 'Новый пароль',
  'password.confirm': 'Повторите новый пароль',
  'password.submit': 'Сменить пароль',
  'home.title': 'Мои тестирования',
  'home.greeting': 'Здравствуйте, {name}!',
  'home.empty': 'Назначенных тестирований пока нет.',
  'common.loading': 'Загрузка…',
  'common.showPassword': 'Показать пароль',
  'common.hidePassword': 'Скрыть пароль',
}

const kk: Record<keyof typeof ru, string> = {
  ...errorsKk,
  'app.title': 'Білімді тестілеу',
  'lang.label': 'Тіл',
  'lang.ru': 'РУС',
  'lang.kk': 'ҚАЗ',
  'login.title': 'Тесттерге кіру',
  'login.login': 'Логин',
  'login.password': 'Құпиясөз',
  'login.submit': 'Кіру',
  'login.linkHint': 'Егер сізге тестке сілтеме жіберілсе, оны ашыңыз — логин енгізудің қажеті жоқ.',
  'nav.logout': 'Шығу',
  'password.title': 'Құпиясөзді ауыстыру',
  'password.forcedHint': 'Құпиясөз сізге тіркеу кезінде берілген. Жалғастыру үшін өз құпиясөзіңізді ойлап табыңыз.',
  'password.current': 'Ағымдағы құпиясөз',
  'password.new': 'Жаңа құпиясөз',
  'password.confirm': 'Жаңа құпиясөзді қайталаңыз',
  'password.submit': 'Құпиясөзді ауыстыру',
  'home.title': 'Менің тестерім',
  'home.greeting': 'Сәлеметсіз бе, {name}!',
  'home.empty': 'Әзірге тағайындалған тест жоқ.',
  'common.loading': 'Жүктелуде…',
  'common.showPassword': 'Құпиясөзді көрсету',
  'common.hidePassword': 'Құпиясөзді жасыру',
}

export type Lang = 'ru' | 'kk'
export const { I18nProvider, useI18n } = createI18n<Lang, typeof ru>({ ru, kk }, 'ru')

const LANG_KEY = 'fs_lang'

/** Язык до входа — из выбора на экране входа, после — из профиля (FR-LANG-8). */
export function savedLang(): Lang {
  try {
    return localStorage.getItem(LANG_KEY) === 'kk' ? 'kk' : 'ru'
  } catch {
    return 'ru'
  }
}

export function saveLang(lang: Lang) {
  try {
    localStorage.setItem(LANG_KEY, lang)
  } catch {
    // приватный режим — язык просто не запомнится
  }
  document.documentElement.lang = lang
}
