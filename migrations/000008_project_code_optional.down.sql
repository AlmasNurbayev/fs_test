-- Возврат обязательного кода: проектам без него код выдаётся по номеру.
DO $$
BEGIN
    IF to_regclass('projects') IS NOT NULL THEN
        UPDATE projects SET code = 'PRJ-' || id WHERE code IS NULL;
        ALTER TABLE projects ALTER COLUMN code SET NOT NULL;
    END IF;
END
$$;
