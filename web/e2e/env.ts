/** Первый администратор стенда: API создаёт его при старте из INITIAL_ADMIN_* (FR-AU-8). */
export const admin = { login: 'e2e-admin', name: 'Администратор E2E', password: 'e2e-first-password', newPassword: 'e2e-admin-password-2' }

/** Файл с сессией администратора после первого входа (admin.setup.ts). */
export const adminState = 'e2e-results/.auth/admin.json'
