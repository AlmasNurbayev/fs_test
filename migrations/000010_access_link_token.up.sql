-- Одноразовую ссылку можно посмотреть повторно (FR-AS-4, решение 94): кроме хеша, по
-- которому проверяется вход, хранится сам токен.
ALTER TABLE access_links ADD COLUMN IF NOT EXISTS token text;

-- У отозванной ссылки токена нет. Новый столбец у прежних строк пуст, поэтому ограничение
-- проходит и на базе с данными.
ALTER TABLE access_links DROP CONSTRAINT IF EXISTS access_links_revoked_token_ck;
ALTER TABLE access_links ADD CONSTRAINT access_links_revoked_token_ck CHECK (revoked_at IS NULL OR token IS NULL);
