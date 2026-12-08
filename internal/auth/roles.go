package auth

import "slices"

// Role — фиксированная роль (FR-ROLE-1). Значения совпадают с CHECK в user_roles.
type Role string

const (
	RoleAdmin     Role = "admin"      // администратор
	RoleAuthor    Role = "author"     // методист
	RoleManager   Role = "manager"    // менеджер (он же тренер)
	RoleClientRep Role = "client_rep" // представитель клиента (FR-RA-4, приоритет S)
	RoleExaminee  Role = "examinee"   // тестируемый
)

// AllRoles — все роли в порядке показа.
var AllRoles = []Role{RoleAdmin, RoleAuthor, RoleManager, RoleClientRep, RoleExaminee}

// StaffRoles — роли сотрудников организатора, которые назначаются в разделе пользователей.
// Тестируемые заводятся через клиентов (этап 1), представители клиента — в v1.1.
var StaffRoles = []Role{RoleAdmin, RoleAuthor, RoleManager}

// Valid — известная ли роль.
func (r Role) Valid() bool { return slices.Contains(AllRoles, r) }

// IsStaff — назначается ли роль в разделе пользователей.
func (r Role) IsStaff() bool { return slices.Contains(StaffRoles, r) }

// Permission — право из матрицы в коде (FR-ROLE-1, раздел 3 и 4.10.3 требований).
// Право отвечает на вопрос «можно ли вообще»; область видимости по клиентам (FR-ROLE-2,
// FR-RA-2) проверяется отдельно через Principal.CanSeeClient.
type Permission string

const (
	PermUsersManage       Permission = "users.manage"       // пользователи и роли (FR-AU-5)
	PermSettingsManage    Permission = "settings.manage"    // настройки системы (FR-AUD-2)
	PermAuditView         Permission = "audit.view"         // журнал аудита (FR-AUD-1)
	PermAPISpec           Permission = "api.spec"           // спецификация и Swagger UI (NFR-M-1)
	PermSessionsAny       Permission = "sessions.any"       // сессии любого пользователя (FR-AU-7)
	PermSessionsExaminees Permission = "sessions.examinees" // сессии тестируемых своих клиентов (FR-AU-7)

	PermCatalogManage   Permission = "catalog.manage"   // ПО, версии, темы (4.2)
	PermQuestionsManage Permission = "questions.manage" // банк вопросов, картинки, импорт (4.3–4.5)
	PermTestsManage     Permission = "tests.manage"     // тестирования (4.6)

	PermClientsManage     Permission = "clients.manage"     // клиенты, проекты, сотрудники (4.1, 4.2)
	PermAssignmentsManage Permission = "assignments.manage" // назначения, повторное тестирование (4.8)
	PermQuestionsExclude  Permission = "questions.exclude"  // отключение вопросов для клиента (FR-Q-10)

	PermReportPersonal      Permission = "reports.personal"        // персональный отчёт: итоги
	PermAttemptDetails      Permission = "reports.attempt_details" // детализация попытки без правильных ответов
	PermAttemptCorrect      Permission = "reports.correct_answers" // правильные ответы в детализации
	PermReportProject       Permission = "reports.project"         // отчёт по проекту
	PermReportQuestionStats Permission = "reports.question_stats"  // аналитика вопросов
	PermReportExport        Permission = "reports.export"          // выгрузка в PDF / XLSX
	PermProtocol            Permission = "reports.protocol"        // протокол проверки знаний
	PermCertificate         Permission = "reports.certificate"     // сертификат
	PermAttemptsAnnul       Permission = "attempts.annul"          // аннулирование и его отмена (4.10.5)
	PermAttemptEvents       Permission = "reports.attempt_events"  // журнал событий попытки
)

// matrix — права ролей сотрудников. Тестируемый работает только со своими данными через /me
// и в матрицу не входит. Менять — доработкой кода (FR-RA-1).
var matrix = map[Role][]Permission{
	RoleAdmin: {
		PermUsersManage, PermSettingsManage, PermAuditView, PermAPISpec, PermSessionsAny, PermSessionsExaminees,
		PermCatalogManage, PermQuestionsManage, PermTestsManage,
		PermClientsManage, PermAssignmentsManage, PermQuestionsExclude,
		PermReportPersonal, PermAttemptDetails, PermAttemptCorrect, PermReportProject,
		PermReportQuestionStats, PermReportExport, PermProtocol, PermCertificate,
		PermAttemptsAnnul, PermAttemptEvents,
	},
	RoleAuthor: {
		PermCatalogManage, PermQuestionsManage, PermTestsManage,
		PermReportPersonal, PermAttemptDetails, PermAttemptCorrect, PermReportProject,
		PermReportQuestionStats, PermReportExport, PermProtocol, PermCertificate,
		PermAttemptEvents,
	},
	// Отдельной должности методиста пока нет, всю его работу выполняет менеджер (решение 85).
	RoleManager: {
		PermSessionsExaminees,
		PermCatalogManage, PermQuestionsManage, PermTestsManage,
		PermClientsManage, PermAssignmentsManage, PermQuestionsExclude,
		PermReportPersonal, PermAttemptDetails, PermAttemptCorrect, PermReportProject,
		PermReportQuestionStats, PermReportExport, PermProtocol, PermCertificate,
		PermAttemptsAnnul, PermAttemptEvents,
	},
	RoleClientRep: {
		PermReportPersonal, PermReportProject, PermReportExport, PermProtocol, PermCertificate,
	},
}

// PermissionsOf — объединение прав ролей, без повторов, в порядке матрицы.
func PermissionsOf(roles []Role) []Permission {
	out := []Permission{}
	for _, r := range AllRoles {
		if !slices.Contains(roles, r) {
			continue
		}
		for _, p := range matrix[r] {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}
