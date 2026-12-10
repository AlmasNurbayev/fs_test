package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	h, err := HashPassword("правильный пароль")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("формат хеша: %s", h)
	}
	ok, err := VerifyPassword(h, "правильный пароль")
	if err != nil || !ok {
		t.Fatalf("верный пароль не принят: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(h, "неправильный пароль")
	if err != nil || ok {
		t.Fatalf("неверный пароль принят: ok=%v err=%v", ok, err)
	}
	h2, _ := HashPassword("правильный пароль")
	if h == h2 {
		t.Fatal("соль не случайна: хеши совпали")
	}
}

func TestVerifyPasswordBadHash(t *testing.T) {
	for _, h := range []string{
		"", "plain", "$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=99999999,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
	} {
		if ok, err := VerifyPassword(h, "x"); ok || err == nil {
			t.Errorf("%q: ok=%v err=%v", h, ok, err)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("123456789", 10); !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("9 символов: %v", err)
	}
	if err := ValidatePassword("ҚазақшаТі", 9); err != nil { // 9 рун, 17 байт
		t.Errorf("длина считается в символах, а не в байтах: %v", err)
	}
	if err := ValidatePassword(strings.Repeat("a", MaxPasswordLength+1), 10); !errors.Is(err, ErrPasswordTooLong) {
		t.Errorf("длинный: %v", err)
	}
	if err := ValidatePassword("1234567890", 10); err != nil {
		t.Errorf("10 символов: %v", err)
	}
}

func TestGeneratePassword(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		p, err := GeneratePassword(10)
		if err != nil {
			t.Fatal(err)
		}
		if len(p) != 10 {
			t.Fatalf("длина %d", len(p))
		}
		if strings.ContainsAny(p, "0O1lIo") {
			t.Fatalf("похожие знаки в %q", p)
		}
		seen[p] = true
	}
	if len(seen) < 50 {
		t.Fatal("повторы паролей")
	}
}

func TestSessionToken(t *testing.T) {
	tok, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(hash) != 32 || !slices.Equal(hash, HashToken(tok)) {
		t.Fatal("хеш токена")
	}
	if !ValidTokenFormat(tok) {
		t.Fatal("свой токен не прошёл проверку формата")
	}
	for _, bad := range []string{"", "abc", tok + "x", strings.Repeat("!", len(tok))} {
		if ValidTokenFormat(bad) {
			t.Errorf("принят %q", bad)
		}
	}
}

func TestLockDuration(t *testing.T) {
	p := DefaultPolicy()
	want := map[int]time.Duration{
		1: 0, 4: 0, 5: time.Minute, 6: 2 * time.Minute, 7: 4 * time.Minute,
		8: 8 * time.Minute, 9: 15 * time.Minute, 50: 15 * time.Minute,
	}
	for n, d := range want {
		if got := p.LockDuration(n); got != d {
			t.Errorf("%d неудач: %v, ожидалось %v", n, got, d)
		}
	}
	p.LoginMaxFailures = 0
	if p.LockDuration(100) != 0 {
		t.Error("порог 0 — блокировка выключена")
	}
}

func TestSessionValid(t *testing.T) {
	p := DefaultPolicy()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ok := SessionState{LastSeenAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), UserActive: true}
	if !p.SessionValid(ok, now) {
		t.Fatal("действующая сессия отклонена")
	}
	cases := map[string]func(s *SessionState){
		"отозвана": func(s *SessionState) { s.Revoked = true },
		"пользователь заблокирован": func(s *SessionState) { s.UserActive = false },
		"абсолютный срок":           func(s *SessionState) { s.ExpiresAt = now },
		"без активности":            func(s *SessionState) { s.LastSeenAt = now.Add(-p.SessionIdle) },
	}
	for name, mut := range cases {
		s := ok
		mut(&s)
		if p.SessionValid(s, now) {
			t.Errorf("%s: сессия принята", name)
		}
	}
	// Решение 119: сессия по ссылке после попытки не гаснет от бездействия, но срок соблюдает.
	result := ok
	result.ResultOnly, result.LastSeenAt = true, now.Add(-2*p.SessionIdle)
	if !p.SessionValid(result, now) {
		t.Error("сессия для результата погасла от бездействия")
	}
	if result.ExpiresAt = now; p.SessionValid(result, now) {
		t.Error("сессия для результата пережила свой срок")
	}
	if NeedsTouch(now.Add(-30*time.Second), now) || !NeedsTouch(now.Add(-time.Minute), now) {
		t.Error("NeedsTouch")
	}
}

func TestMatrix(t *testing.T) {
	// Выборочные строки матрицы 4.10.3 и раздела 3 требований.
	cases := []struct {
		role Role
		perm Permission
		want bool
	}{
		{RoleAdmin, PermUsersManage, true},
		{RoleAuthor, PermUsersManage, false},
		{RoleManager, PermUsersManage, false},
		{RoleAuthor, PermAttemptCorrect, true},
		{RoleManager, PermAttemptCorrect, true},
		{RoleManager, PermAttemptsAnnul, true},
		{RoleAuthor, PermAttemptsAnnul, false},
		{RoleClientRep, PermAttemptDetails, false},
		{RoleClientRep, PermReportProject, true},
		{RoleManager, PermReportQuestionStats, true},
		{RoleAuthor, PermClientsManage, false},
		{RoleManager, PermQuestionsManage, true},
		{RoleManager, PermCatalogManage, true},
		{RoleManager, PermTestsManage, true},
		{RoleManager, PermSettingsManage, false},
		{RoleExaminee, PermReportPersonal, false},
		{RoleManager, PermSessionsExaminees, true},
		{RoleManager, PermSessionsAny, false},
	}
	for _, c := range cases {
		p := &Principal{Roles: []Role{c.role}}
		if got := p.Can(c.perm); got != c.want {
			t.Errorf("%s / %s = %v, ожидалось %v", c.role, c.perm, got, c.want)
		}
	}
	// У администратора — все права матрицы.
	all := PermissionsOf(AllRoles)
	admin := PermissionsOf([]Role{RoleAdmin})
	for _, p := range all {
		if !slices.Contains(admin, p) {
			t.Errorf("у администратора нет права %s", p)
		}
	}
	// Объединение ролей без повторов.
	both := PermissionsOf([]Role{RoleAuthor, RoleManager})
	if len(both) != len(slices.Compact(slices.Sorted(slices.Values(both)))) {
		t.Error("повторы в правах")
	}
	var nilP *Principal
	if nilP.Can(PermReportPersonal) || nilP.Has(RoleAdmin) {
		t.Error("nil Principal")
	}
}

func TestClientScope(t *testing.T) {
	cases := []struct {
		name string
		p    Principal
		all  bool
		ids  []int64
		see7 bool
	}{
		{"админ", Principal{Roles: []Role{RoleAdmin}, ClientIDs: []int64{1}}, true, nil, true},
		{"методист", Principal{Roles: []Role{RoleAuthor}}, true, nil, true},
		{"менеджер без привязок", Principal{Roles: []Role{RoleManager}}, true, nil, true},
		{"менеджер с привязками", Principal{Roles: []Role{RoleManager}, ClientIDs: []int64{1, 2}}, false, []int64{1, 2}, false},
		{"представитель", Principal{Roles: []Role{RoleClientRep}, ClientIDs: []int64{7}}, false, []int64{7}, true},
		{"тестируемый", Principal{Roles: []Role{RoleExaminee}}, false, nil, false},
		{"менеджер и методист", Principal{Roles: []Role{RoleManager, RoleAuthor}, ClientIDs: []int64{1}}, true, nil, true},
	}
	for _, c := range cases {
		all, ids := c.p.ClientScope()
		if all != c.all || !slices.Equal(ids, c.ids) {
			t.Errorf("%s: all=%v ids=%v", c.name, all, ids)
		}
		if c.p.CanSeeClient(7) != c.see7 {
			t.Errorf("%s: CanSeeClient(7)", c.name)
		}
	}
}

func TestRoles(t *testing.T) {
	if !RoleManager.Valid() || Role("root").Valid() {
		t.Error("Valid")
	}
	if !RoleAuthor.IsStaff() || RoleExaminee.IsStaff() || RoleClientRep.IsStaff() {
		t.Error("IsStaff")
	}
}

func TestBurnPasswordCheck(t *testing.T) {
	BurnPasswordCheck("x") // не паникует; время — порядка настоящей проверки
}
