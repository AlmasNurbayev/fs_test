package apierr

import "net/http"

// Ошибки прохождения тестирования (разд. 4.9). Тестируемому не сообщается ничего о
// вопросах и банке.
var (
	ErrAssignmentNotStarted = New(http.StatusConflict, "assignment_not_started", "Тестирование ещё не открыто")
	ErrAssignmentExpired    = New(http.StatusConflict, "assignment_expired", "Срок прохождения истёк")
	ErrNoAttemptsLeft       = New(http.StatusConflict, "no_attempts_left", "Попыток не осталось")
	// Вопросы отключили после назначения (FR-T-4): подробности видит менеджер.
	ErrQuestionsUnavailable = New(http.StatusConflict, "questions_unavailable",
		"Сейчас начать тестирование нельзя. Сообщите об этом менеджеру")
	ErrAttemptFinished   = New(http.StatusConflict, "attempt_finished", "Попытка уже завершена")
	ErrAttemptInProgress = New(http.StatusConflict, "attempt_in_progress", "Результат будет доступен после завершения попытки")
	ErrQuestionNotIssued = New(http.StatusConflict, "question_not_issued", "Вопрос ещё не открыт")
	// Аннулировать можно только завершённую попытку (FR-AN-1).
	ErrAttemptNotFinished = New(http.StatusConflict, "attempt_not_finished",
		"Попытка ещё идёт: аннулировать можно только завершённую, идущую сначала завершают отзывом назначения")
)
