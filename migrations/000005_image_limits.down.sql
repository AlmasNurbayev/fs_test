-- Откат лимитов картинок: настройка стороны убирается, размер файла возвращается к 5 МБ, если
-- его не меняли. Повторный откат проходит и тогда, когда таблицы настроек уже нет.
DO $$
BEGIN
    IF to_regclass('settings') IS NOT NULL THEN
        DELETE FROM settings WHERE key = 'image_max_side';
        UPDATE settings SET value = '5242880', updated_at = now()
        WHERE key = 'image_max_bytes' AND value = '2097152' AND updated_by IS NULL;
    END IF;
END $$;
