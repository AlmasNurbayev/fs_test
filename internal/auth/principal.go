package auth

import "slices"

// Principal — кто делает запрос: пользователь, его роли и область видимости.
// Собирается из сессии в каждом запросе (FR-AU-2, NFR-S-2).
type Principal struct {
	UserID        int64
	SessionID     int64
	Login         string
	FullName      string
	Email         *string
	PreferredLang string
	// LinkAssignmentID — назначение, по ссылке которого открыта сессия; 0 — вход по паролю.
	// Такой сессии доступно только это назначение (FR-AS-4).
	LinkAssignmentID int64
	// LinkID — сама эта ссылка: сессии по ней доступна только её попытка.
	LinkID int64
	// MustChangePassword — до смены пароля доступны только профиль, смена пароля и выход (FR-AU-8).
	MustChangePassword bool
	Roles              []Role
	// ClientIDs — привязанные клиенты (user_clients): ограничение менеджера (FR-ROLE-2)
	// или клиент представителя (FR-RA-4).
	ClientIDs []int64
}

// ViaLink — вход по одноразовой ссылке.
func (p *Principal) ViaLink() bool { return p != nil && p.LinkAssignmentID != 0 }

// Has — есть ли у пользователя роль.
func (p *Principal) Has(r Role) bool { return p != nil && slices.Contains(p.Roles, r) }

// Can — есть ли право хотя бы у одной из ролей.
func (p *Principal) Can(perm Permission) bool {
	if p == nil {
		return false
	}
	for _, r := range p.Roles {
		if slices.Contains(matrix[r], perm) {
			return true
		}
	}
	return false
}

// Permissions — все права пользователя.
func (p *Principal) Permissions() []Permission { return PermissionsOf(p.Roles) }

// ClientScope — область видимости по клиентам (FR-ROLE-2, FR-RA-2):
// администратор и методист (роль пока не используется) видят всех клиентов; менеджер без привязок — всех,
// с привязками — только их; представитель клиента — только своего.
// all=false и пустой ids — клиентов не видно (например, у тестируемого).
func (p *Principal) ClientScope() (all bool, ids []int64) {
	if p == nil {
		return false, nil
	}
	if p.Has(RoleAdmin) || p.Has(RoleAuthor) {
		return true, nil
	}
	if p.Has(RoleManager) && len(p.ClientIDs) == 0 {
		return true, nil
	}
	if p.Has(RoleManager) || p.Has(RoleClientRep) {
		return false, slices.Clone(p.ClientIDs)
	}
	return false, nil
}

// CanSeeClient — входит ли клиент в область видимости.
func (p *Principal) CanSeeClient(clientID int64) bool {
	all, ids := p.ClientScope()
	return all || slices.Contains(ids, clientID)
}
