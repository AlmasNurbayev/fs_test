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
	// Клиент в архиве: проект у него не заводят и из архива не возвращают (FR-PT-1).
	ErrClientArchived = New(http.StatusConflict, "client_archived", "Клиент в архиве")
	// Проект нельзя удалить: в нём есть тесты (FR-PT-1).
	ErrProjectInUse = New(http.StatusConflict, "project_in_use", "В проекте есть тесты: его можно только архивировать")
	// ПО или версию нельзя удалить: на них ссылаются версии, вопросы или тесты (FR-PT-7).
	ErrSoftwareInUse = New(http.StatusConflict, "software_in_use", "ПО или версия уже используются: их можно только архивировать")
	// Табельный номер уже у другого сотрудника клиента (examinees_client_personnel_no_uq).
	ErrPersonnelNoTaken = New(http.StatusConflict, "personnel_no_taken",
		"Этот табельный номер уже у другого сотрудника клиента")
)
