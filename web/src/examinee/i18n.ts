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
  'home.inProgress': 'В процессе',
  'home.available': 'Доступные',
  'home.finished': 'Завершённые',
  'home.back': 'К списку тестирований',
  'home.open': 'Открыть',
  'assignment.deadline': 'Пройти до',
  'assignment.opens': 'Откроется',
  'assignment.attemptsLeft': 'Осталось попыток',
  'assignment.attemptsOf': '{left} из {total}',
  'assignment.expired': 'Срок истёк',
  'assignment.done': 'Завершено',
  'instruction.title': 'Инструкция',
  'instruction.questions': 'Вопросов',
  'instruction.time': 'Время на прохождение',
  'instruction.minutes': '{n} мин',
  'instruction.noLimit': 'без ограничения',
  'instruction.pass': 'Проходной балл',
  'instruction.percent': '{n} %',
  'instruction.points': '{n} баллов',
  'instruction.language': 'Язык тестирования',
  'instruction.languageOnce': 'Язык выбирается один раз перед стартом и во время прохождения не меняется.',
  'instruction.ru': 'Русский',
  'instruction.kk': 'Қазақша',
  'instruction.start': 'Начать',
  'instruction.soon': 'Начать пока нельзя: прохождение ещё не готово.',
  'instruction.notOpen': 'Тестирование ещё не открылось.',
  'instruction.missing': 'Тестирование не найдено: возможно, назначение отозвали.',
  'link.entering': 'Открываем тестирование…',
  'link.opens': 'Откроется {date} ({zone}).',
  'link.retry': 'Повторить',
  'link.home': 'На главную',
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
  'home.title': 'Менің тестілеулерім',
  'home.greeting': 'Сәлеметсіз бе, {name}!',
  'home.empty': 'Әзірге тағайындалған тестілеу жоқ.',
  'home.inProgress': 'Өтіп жатқандар',
  'home.available': 'Қолжетімді',
  'home.finished': 'Аяқталғандар',
  'home.back': 'Тестілеулер тізіміне',
  'home.open': 'Ашу',
  'assignment.deadline': 'Өту мерзімі',
  'assignment.opens': 'Ашылады',
  'assignment.attemptsLeft': 'Қалған талпыныс',
  'assignment.attemptsOf': '{total} ішінен {left}',
  'assignment.expired': 'Мерзімі өтті',
  'assignment.done': 'Аяқталды',
  'instruction.title': 'Нұсқаулық',
  'instruction.questions': 'Сұрақ саны',
  'instruction.time': 'Өтуге берілетін уақыт',
  'instruction.minutes': '{n} мин',
  'instruction.noLimit': 'шектеусіз',
  'instruction.pass': 'Өту балы',
  'instruction.percent': '{n} %',
  'instruction.points': '{n} балл',
  'instruction.language': 'Тестілеу тілі',
  'instruction.languageOnce': 'Тіл бастар алдында бір рет таңдалады және тестілеу кезінде өзгермейді.',
  'instruction.ru': 'Русский',
  'instruction.kk': 'Қазақша',
  'instruction.start': 'Бастау',
  'instruction.soon': 'Әзірге бастау мүмкін емес: тестілеуден өту әлі дайын емес.',
  'instruction.notOpen': 'Тестілеу әлі ашылған жоқ.',
  'instruction.missing': 'Тестілеу табылмады: тағайындау кері қайтарылған болуы мүмкін.',
  'link.entering': 'Тестілеу ашылуда…',
  'link.opens': '{date} ({zone}) ашылады.',
  'link.retry': 'Қайталау',
  'link.home': 'Басты бетке',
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
