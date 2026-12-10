-- Откат 000004: записи журнала в режиме «обновить существующие» удаляются (на них ничего не
-- ссылается: questions.import_id ставится только созданным вопросам), тема снова обязательна.
-- Повторный запуск безопасен и на базе без таблицы (NFR-M-2b).
DO $$
BEGIN
    IF to_regclass('public.imports') IS NOT NULL THEN
        DELETE FROM imports WHERE mode = 'update';
        ALTER TABLE imports DROP CONSTRAINT IF EXISTS imports_mode_form_ck;
        ALTER TABLE imports ALTER COLUMN topic_id SET NOT NULL;
        ALTER TABLE imports DROP CONSTRAINT IF EXISTS imports_mode_check;
        ALTER TABLE imports ADD CONSTRAINT imports_mode_check CHECK (mode IN ('add', 'add_update'));
    END IF;
END $$;
