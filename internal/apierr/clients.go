package apierr

import "net/http"

// Ошибки справочников (FR-CL-*, FR-PT-*).
var (
	// Клиента нельзя удалить: с ним связаны данные или это единственный клиент менеджера (FR-CL-3).
	ErrClientInUse = New(http.StatusConflict, "client_in_use", "С клиентом связаны данные: его можно только архивировать")
	// В списке автогенерации есть совпадения с сотрудниками клиента или внутри списка;
	// details.rows — какие строки и с кем совпали (решение 70).
	ErrExamineeDuplicates = New(http.StatusConflict, "examinee_duplicates",
		"В списке есть сотрудники, которые уже заведены у клиента или повторяются")
	// Клиент в архиве: у него ничего не заводят и не возвращают из архива (FR-ARC-1).
	ErrClientArchived = New(http.StatusConflict, "client_archived", "Клиент в архиве")
	// Проект нельзя удалить: в нём есть тестирования (FR-PT-1).
	ErrProjectInUse = New(http.StatusConflict, "project_in_use", "В проекте есть тестирования: его можно только архивировать")
	// Проект в архиве: тестирования в нём не создают и не публикуют (решение 78).
	ErrProjectArchived = New(http.StatusConflict, "project_archived", "Проект в архиве")
	// Тестирование уже назначалось: его не меняют, а копируют (FR-T-14).
	ErrTestAssigned = New(http.StatusConflict, "test_assigned",
		"Тестирование уже назначалось: изменить его нельзя")
	// Тестирование в архиве: сначала его возвращают (FR-ARC-2).
	ErrTestArchived = New(http.StatusConflict, "test_archived", "Тестирование в архиве: сначала верните его из архива")
	// В правилах — материал клиента: в проект другого клиента копировать нельзя (FR-OWN-3).
	ErrTestClientMaterial = New(http.StatusConflict, "test_client_material",
		"Тестирование использует материал клиента: скопировать его другому клиенту нельзя")
	// Вопросов не хватает на отмеченных языках; какие правила — в details.shortages (FR-T-4).
	ErrNotEnoughQuestions = New(http.StatusUnprocessableEntity, "not_enough_questions",
		"Вопросов не хватает для тестирования на выбранных языках")
	// ПО или версию нельзя удалить: на них ссылаются версии, вопросы или тестирования (FR-PT-7).
	ErrSoftwareInUse = New(http.StatusConflict, "software_in_use", "ПО или версия уже используются: их можно только архивировать")
	// Тему нельзя удалить: у неё есть подтемы, вопросы, импорты или правила тестирований (FR-PT-4).
	ErrTopicInUse = New(http.StatusConflict, "topic_in_use",
		"У темы есть подтемы, вопросы или она используется в тестированиях: её можно только архивировать")
	// Тема выше в архиве: в архивной ветке не создают и не возвращают темы, в неё не переносят (решение 72).
	ErrTopicParentArchived = New(http.StatusConflict, "topic_parent_archived",
		"Тема выше в архиве: сначала верните её из архива")
	// Тема в архиве (сама или тема выше): в неё не добавляют и не переносят вопросы (FR-ARC-2).
	ErrTopicArchived = New(http.StatusConflict, "topic_archived", "Тема в архиве")
	// Массовое действие отклонено целиком; причины по вопросам — в details.items (FR-Q-5).
	ErrBulkRejected = New(http.StatusConflict, "bulk_rejected",
		"Действие не выполнено: часть выбранных вопросов для него не подходит")
	// Вопрос уже попадал в попытки: его не правят и не удаляют (FR-Q-7).
	ErrQuestionUsed = New(http.StatusConflict, "question_used",
		"Вопрос уже использовался в тестировании: изменить и удалить его нельзя")
	// Вопрос входит в набор тестирования: его только отключают (FR-T-9).
	ErrQuestionInTest = New(http.StatusConflict, "question_in_test",
		"Вопрос входит в набор тестирования: удалить его нельзя, можно только отключить")
	// Назначают только опубликованное тестирование (FR-T-12).
	ErrTestNotPublished = New(http.StatusConflict, "test_not_published", "Тестирование не опубликовано")
	// С публикации вопросы отключили или темы ушли в архив: назначать нечего.
	ErrTestNotReady = New(http.StatusConflict, "test_not_ready",
		"Тестирование сейчас нельзя назначить: проверьте, хватает ли вопросов")
	// Действие над назначениями отклонено целиком; причины — в details.items (FR-AS-6, FR-AS-7).
	ErrAssignmentsRejected = New(http.StatusConflict, "assignments_rejected",
		"Действие не выполнено: часть выбранных назначений для него не подходит")
	// Вход по одноразовой ссылке (FR-AS-4); у link_not_started в details — когда откроется.
	ErrLinkInvalid    = New(http.StatusNotFound, "link_invalid", "Ссылка не действует")
	ErrLinkExpired    = New(http.StatusConflict, "link_expired", "Срок прохождения по ссылке истёк")
	ErrLinkNotStarted = New(http.StatusConflict, "link_not_started", "Тестирование по ссылке ещё не открыто")
	// Табельный номер уже у другого сотрудника клиента (examinees_client_personnel_no_uq).
	ErrPersonnelNoTaken = New(http.StatusConflict, "personnel_no_taken",
		"Этот табельный номер уже у другого сотрудника клиента")
)
