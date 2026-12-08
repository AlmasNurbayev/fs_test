ALTER TABLE IF EXISTS access_links DROP CONSTRAINT IF EXISTS access_links_revoked_token_ck;
ALTER TABLE IF EXISTS access_links DROP COLUMN IF EXISTS token;
