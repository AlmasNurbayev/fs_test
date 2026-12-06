package apierr

import "net/http"

// Ошибки справочников (FR-CL-*, FR-PT-*).
var (
	// Клиента нельзя удалить: с ним связаны данные или это единственный клиент менеджера (FR-CL-3).
	ErrClientInUse = New(http.StatusConflict, "client_in_use", "С клиентом связаны данные: его можно только архивировать")
)
