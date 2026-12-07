-- Откат релиза в версиях ПО. Версии с ненулевым релизом (3.1.25) в прежней схеме не выразить,
-- поэтому они удаляются; версии с релизом 0 становятся прежними «3.1». Если на удаляемую версию
-- ссылаются вопросы или тесты, внешний ключ остановит откат — такие ссылки нужно сначала
-- перевести на версию с релизом 0. Найти их:
--   SELECT v.id, v.major, v.minor, v.release FROM software_versions v WHERE v.release > 0
--     AND (EXISTS (SELECT 1 FROM questions q WHERE v.id IN (q.version_from_id, q.version_to_id))
--       OR EXISTS (SELECT 1 FROM tests t WHERE t.software_version_id = v.id));
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'software_versions' AND column_name = 'release') THEN
        DELETE FROM software_versions WHERE release > 0;
    END IF;
END $$;

ALTER TABLE IF EXISTS software_versions DROP COLUMN IF EXISTS sort_key;
ALTER TABLE IF EXISTS software_versions DROP CONSTRAINT IF EXISTS software_versions_number_uq;
ALTER TABLE IF EXISTS software_versions DROP CONSTRAINT IF EXISTS software_versions_software_id_major_minor_key;
ALTER TABLE IF EXISTS software_versions ADD CONSTRAINT software_versions_software_id_major_minor_key UNIQUE (software_id, major, minor);
ALTER TABLE IF EXISTS software_versions DROP CONSTRAINT IF EXISTS software_versions_release_ck;
ALTER TABLE IF EXISTS software_versions DROP COLUMN IF EXISTS release;
ALTER TABLE IF EXISTS software_versions ADD COLUMN IF NOT EXISTS sort_key integer
    GENERATED ALWAYS AS (major * 10000 + minor) STORED;
