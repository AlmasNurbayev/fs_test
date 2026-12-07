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
	// Проект нельзя удалить: в нём есть тесты (FR-PT-1).
	ErrProjectInUse = New(http.StatusConflict, "project_in_use", "В проекте есть тесты: его можно только архивировать")
	// ПО или версию нельзя удалить: на них ссылаются версии, вопросы или тесты (FR-PT-7).
	ErrSoftwareInUse = New(http.StatusConflict, "software_in_use", "ПО или версия уже используются: их можно только архивировать")
	// Тему нельзя удалить: у неё есть подтемы, вопросы, импорты или правила тестов (FR-PT-4).
	ErrTopicInUse = New(http.StatusConflict, "topic_in_use",
		"У темы есть подтемы, вопросы или она используется в тестах: её можно только архивировать")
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
	// Табельный номер уже у другого сотрудника клиента (examinees_client_personnel_no_uq).
	ErrPersonnelNoTaken = New(http.StatusConflict, "personnel_no_taken",
		"Этот табельный номер уже у другого сотрудника клиента")
)
