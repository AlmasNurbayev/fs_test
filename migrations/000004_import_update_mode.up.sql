-- Режим импорта «обновить существующие» (FR-IMP-5, решение 113). Вопросы находятся по ID,
-- их тема, владелец, ПО и версии не меняются, поэтому у такой записи журнала нет темы,
-- владельца и ПО. Значение 'add_update' остаётся только для записей, загруженных раньше:
-- новые импорты бывают 'add' и 'update'.
--
-- Все прежние записи — 'add' или 'add_update' с темой, поэтому новые проверки на стендах с
-- данными не упадут. Проверить заранее (должно вернуть 0):
--   SELECT count(*) FROM imports WHERE topic_id IS NULL OR mode NOT IN ('add', 'add_update');
ALTER TABLE imports DROP CONSTRAINT IF EXISTS imports_mode_check;
ALTER TABLE imports ADD CONSTRAINT imports_mode_check CHECK (mode IN ('add', 'add_update', 'update'));

ALTER TABLE imports ALTER COLUMN topic_id DROP NOT NULL;

-- У обновления нет параметров формы, у добавления тема обязательна (как было).
ALTER TABLE imports DROP CONSTRAINT IF EXISTS imports_mode_form_ck;
ALTER TABLE imports ADD CONSTRAINT imports_mode_form_ck CHECK (
    CASE WHEN mode = 'update'
         THEN topic_id IS NULL AND owner_client_id IS NULL AND software_id IS NULL
         ELSE topic_id IS NOT NULL
    END);
