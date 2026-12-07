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
	// Табельный номер уже у другого сотрудника клиента (examinees_client_personnel_no_uq).
	ErrPersonnelNoTaken = New(http.StatusConflict, "personnel_no_taken",
		"Этот табельный номер уже у другого сотрудника клиента")
)
