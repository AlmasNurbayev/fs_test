// Тексты ошибок API по коду (apierr) и кодов ошибок полей — общие для обоих интерфейсов.
// Сервер присылает code, текст берётся отсюда; message сервера — запасной вариант.

export const errorsRu = {
  'error.network': 'Нет связи с сервером. Проверьте подключение и повторите.',
  'error.internal': 'Ошибка на сервере. Повторите позже.',
  'error.unknown': 'Что-то пошло не так. Повторите позже.',
  'error.unavailable': 'Сервис временно недоступен. Повторите позже.',
  'error.invalid_credentials': 'Неверный логин или пароль',
  'error.login_locked': 'Слишком много неудачных попыток. Повторите через {seconds} с.',
  'error.too_many_requests': 'Слишком много запросов. Повторите через {seconds} с.',
  'error.csrf_failed': 'Запрос отклонён. Обновите страницу.',
  'error.unauthenticated': 'Сессия завершена. Войдите снова.',
  'error.forbidden': 'Недостаточно прав',
  'error.not_found': 'Не найдено',
  'error.validation_failed': 'Проверьте заполнение полей',
  'error.wrong_password': 'Текущий пароль указан неверно',
  'error.password_change_required': 'Сначала смените пароль',
  'error.session_is_current': 'Текущую сессию завершает выход из системы',
  'error.last_admin': 'Нельзя оставить систему без активного администратора',
  'error.cannot_modify_self': 'Нельзя снять с себя роль администратора или заблокировать себя',
  'error.user_not_staff': 'Тестируемые и представители клиента изменяются в разделе клиентов',
  'error.unknown_client': 'Клиент не найден',
  'error.already_exists': 'Такая запись уже есть',
  'error.client_in_use': 'С клиентом связаны данные: его можно только архивировать',
  'error.examinee_duplicates': 'В списке есть сотрудники, которые уже заведены у клиента или повторяются',
  'error.personnel_no_taken': 'Этот табельный номер уже у другого сотрудника клиента',
  'error.client_archived': 'Клиент в архиве: сначала верните его из архива',
  'error.project_in_use': 'В проекте есть тесты: его можно только архивировать',
  'error.software_in_use': 'ПО или версия уже используются: их можно только архивировать',
  'error.topic_in_use': 'У темы есть подтемы или вопросы, либо она используется в тестах: её можно только архивировать',
  'error.topic_parent_archived': 'Тема выше в архиве: сначала верните её из архива',
  'error.bulk_rejected': 'Действие не выполнено: часть отмеченных вопросов для него не подходит',
  'error.topic_archived': 'Тема в архиве: выберите действующую тему или верните эту из архива',
  'error.question_used': 'Вопрос уже попадал в попытки: изменить можно только тему, «версию по» и активность',
  'field.required': 'Обязательное поле',
  'field.invalid': 'Неверное значение',
  'field.too_short': 'Не короче {min} символов',
  'field.too_long': 'Слишком длинное значение',
  'field.mismatch': 'Пароли не совпадают',
  'field.too_many': 'Слишком много строк: не больше 200',
  'field.position_or_department': 'Укажите должность или подразделение',
  'field.same_password': 'Новый пароль совпадает с текущим',
  'field.login_format': 'Латинские буквы, цифры и . _ @ -, от 3 до 64 символов',
  'field.email': 'Неверный адрес e-mail',
  'field.manager_only': 'Ограничение по клиентам — только у менеджера',
  'field.taken': 'Уже занято у другого сотрудника клиента',
  'field.people_line': 'В каждой строке нужно ФИО не длиннее 200 символов',
  'field.personnel_no_long': 'Табельный номер — не длиннее 50 символов',
  'field.version_number': 'Целое число от 0 до 9999',
  'field.cycle': 'Нельзя перенести тему в саму себя или в её подтему',
  'field.bulk_not_found': 'вопрос уже удалён',
  'field.bulk_foreign_owner': 'другой владелец, чем у темы',
  'field.bulk_question_used': 'был в попытках, удалить нельзя — можно только отключить',
  'field.weight': 'Число больше 0 и не больше 9999,99, не мельче сотых',
  'field.options_count': 'Нужно от 2 до 10 вариантов ответа',
  'field.any_language': 'Заполните вопрос на русском или казахском',
  'field.language_text': 'Заполните и текст вопроса на этом языке',
  'field.options_ru': 'Заполните все варианты на русском',
  'field.options_kk': 'Заполните все варианты на казахском',
  'field.not_image': 'Это не картинка PNG, JPEG, GIF или WebP',
  'field.side_too_large': 'Картинка слишком велика: ширина и высота — не больше {px} пикселей',
  'field.too_large': 'Файл слишком большой: не больше {mb} МБ',
  'field.too_many_images': 'У вопроса не больше 10 картинок',
  'field.foreign_image': 'Картинка другого владельца: загрузите её заново',
  'field.option_text': 'Заполните каждый вариант ответа (не длиннее 1000 символов)',
  'field.no_correct': 'Отметьте правильный вариант',
  'field.single_correct': 'У вопроса с одним ответом правильный вариант только один',
  'field.archived': 'Значение в архиве: выберите другое',
  'field.before_from': 'Версия «по» раньше версии «с»',
  'field.foreign_owner': 'Нужна тема того же владельца',
}

export type ErrorKey = keyof typeof errorsRu

// Казахские тексты — для интерфейса тестируемого (FR-LANG-8).
export const errorsKk: Record<ErrorKey, string> = {
  'error.network': 'Сервермен байланыс жоқ. Қосылымды тексеріп, қайталаңыз.',
  'error.internal': 'Серверде қате орын алды. Кейінірек қайталаңыз.',
  'error.unknown': 'Бірдеңе дұрыс болмады. Кейінірек қайталаңыз.',
  'error.unavailable': 'Қызмет уақытша қолжетімсіз. Кейінірек қайталаңыз.',
  'error.invalid_credentials': 'Логин немесе құпиясөз қате',
  'error.login_locked': 'Сәтсіз әрекеттер тым көп. {seconds} с кейін қайталаңыз.',
  'error.too_many_requests': 'Сұраулар тым көп. {seconds} с кейін қайталаңыз.',
  'error.csrf_failed': 'Сұрау қабылданбады. Бетті жаңартыңыз.',
  'error.unauthenticated': 'Сессия аяқталды. Қайта кіріңіз.',
  'error.forbidden': 'Құқық жеткіліксіз',
  'error.not_found': 'Табылмады',
  'error.validation_failed': 'Өрістердің толтырылуын тексеріңіз',
  'error.wrong_password': 'Ағымдағы құпиясөз қате',
  'error.password_change_required': 'Алдымен құпиясөзді ауыстырыңыз',
  'error.session_is_current': 'Ағымдағы сессия жүйеден шығу арқылы аяқталады',
  'error.last_admin': 'Жүйені белсенді әкімшісіз қалдыруға болмайды',
  'error.cannot_modify_self': 'Өзіңізден әкімші рөлін алуға немесе өзіңізді бұғаттауға болмайды',
  'error.user_not_staff': 'Тестіленушілер мен клиент өкілдері клиенттер бөлімінде өзгертіледі',
  'error.unknown_client': 'Клиент табылмады',
  'error.already_exists': 'Мұндай жазба бар',
  'error.client_in_use': 'Клиентке байланысты деректер бар: оны тек мұрағаттауға болады',
  'error.examinee_duplicates': 'Тізімде клиентте бұрыннан бар немесе қайталанатын қызметкерлер бар',
  'error.personnel_no_taken': 'Бұл табель нөмірі клиенттің басқа қызметкерінде бар',
  'error.client_archived': 'Клиент мұрағатта: алдымен оны мұрағаттан қайтарыңыз',
  'error.project_in_use': 'Жобада тесттер бар: оны тек мұрағаттауға болады',
  'error.software_in_use': 'БҚ немесе нұсқа қолданылуда: оларды тек мұрағаттауға болады',
  'error.topic_in_use': 'Тақырыпта ішкі тақырыптар немесе сұрақтар бар не ол тесттерде қолданылады: оны тек мұрағаттауға болады',
  'error.topic_parent_archived': 'Жоғарыдағы тақырып мұрағатта: алдымен оны мұрағаттан қайтарыңыз',
  'error.bulk_rejected': 'Әрекет орындалмады: белгіленген сұрақтардың бір бөлігі оған сәйкес келмейді',
  'error.topic_archived': 'Тақырып мұрағатта: қолданыстағы тақырыпты таңдаңыз немесе мұны мұрағаттан қайтарыңыз',
  'error.question_used': 'Сұрақ әрекеттерде қолданылған: тек тақырыпты, «нұсқаға дейін» мәнін және белсенділікті өзгертуге болады',
  'field.required': 'Міндетті өріс',
  'field.invalid': 'Мәні қате',
  'field.too_short': 'Кемінде {min} таңба',
  'field.too_long': 'Мәні тым ұзын',
  'field.mismatch': 'Құпиясөздер сәйкес келмейді',
  'field.too_many': 'Жолдар тым көп: 200-ден аспауы керек',
  'field.position_or_department': 'Лауазымды немесе бөлімшені көрсетіңіз',
  'field.same_password': 'Жаңа құпиясөз ағымдағысымен бірдей',
  'field.login_format': 'Латын әріптері, сандар және . _ @ -, 3-тен 64 таңбаға дейін',
  'field.email': 'E-mail мекенжайы қате',
  'field.manager_only': 'Клиенттер бойынша шектеу тек менеджерде болады',
  'field.taken': 'Клиенттің басқа қызметкерінде бар',
  'field.people_line': 'Әр жолда ұзындығы 200 таңбадан аспайтын аты-жөні болуы керек',
  'field.personnel_no_long': 'Табель нөмірі 50 таңбадан аспауы керек',
  'field.version_number': '0-ден 9999-ға дейінгі бүтін сан',
  'field.cycle': 'Тақырыпты өзіне немесе өзінің ішкі тақырыбына көшіруге болмайды',
  'field.bulk_not_found': 'сұрақ жойылған',
  'field.bulk_foreign_owner': 'тақырыптың иеленушісінен өзге',
  'field.bulk_question_used': 'әрекеттерде болған, жоюға болмайды — тек өшіруге болады',
  'field.weight': '0-ден үлкен және 9999,99-дан аспайтын, жүздік дәлдіктегі сан',
  'field.options_count': '2-ден 10-ға дейін жауап нұсқасы керек',
  'field.any_language': 'Сұрақты орыс немесе қазақ тілінде толтырыңыз',
  'field.language_text': 'Сұрақтың осы тілдегі мәтінін де толтырыңыз',
  'field.options_ru': 'Барлық нұсқаларды орысша толтырыңыз',
  'field.options_kk': 'Барлық нұсқаларды қазақша толтырыңыз',
  'field.not_image': 'Бұл PNG, JPEG, GIF немесе WebP суреті емес',
  'field.side_too_large': 'Сурет тым үлкен: ені мен биіктігі {px} пиксельден аспауы керек',
  'field.too_large': 'Файл тым үлкен: {mb} МБ-тан аспауы керек',
  'field.too_many_images': 'Сұрақта 10 суреттен аспауы керек',
  'field.foreign_image': 'Сурет басқа иеленушінікі: оны қайта жүктеңіз',
  'field.option_text': 'Әр жауап нұсқасын толтырыңыз (1000 таңбадан аспауы керек)',
  'field.no_correct': 'Дұрыс нұсқаны белгілеңіз',
  'field.single_correct': 'Бір жауапты сұрақта дұрыс нұсқа біреу ғана',
  'field.archived': 'Мәні мұрағатта: басқасын таңдаңыз',
  'field.before_from': '«Дейін» нұсқасы «бастап» нұсқасынан ерте',
  'field.foreign_owner': 'Сол иеленушінің тақырыбы қажет',
}

type TryT = (key: string, vars?: Record<string, string | number>) => string | undefined

interface ApiLikeError {
  code: string
  message: string
  retryAfter: number | null
}

function isApiLike(err: unknown): err is ApiLikeError {
  return typeof err === 'object' && err !== null && 'code' in err && 'retryAfter' in err
}

/** Текст ошибки для пользователя: по коду из словаря, иначе message сервера. */
export function errorText(err: unknown, tryT: TryT): string {
  if (isApiLike(err)) {
    return tryT(`error.${err.code}`, { seconds: err.retryAfter ?? 60 }) ?? (err.message || tryT('error.unknown') || '')
  }
  return tryT('error.unknown') ?? ''
}

/** Текст ошибки поля: message схемы Zod или код сервера — это ключ field.* словаря. */
export function fieldText(code: string, tryT: TryT, vars?: Record<string, string | number>): string {
  const key = code.startsWith('field.') ? code : `field.${code}`
  return tryT(key, vars) ?? code
}
