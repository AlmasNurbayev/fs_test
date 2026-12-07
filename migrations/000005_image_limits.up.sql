-- Лимиты картинок по умолчанию (FR-IMG-3, решение 76): файл не больше 2 МБ, каждая сторона —
-- не больше 2000 пикселей. Размер файла меняется, только если стоит прежнее значение по
-- умолчанию: заданное администратором не затирается. Уже загруженные картинки не трогаются —
-- лимиты проверяются при загрузке.
INSERT INTO settings (key, value) VALUES ('image_max_side', '2000') ON CONFLICT (key) DO NOTHING;

UPDATE settings SET value = '2097152', updated_at = now()
WHERE key = 'image_max_bytes' AND value = '5242880' AND updated_by IS NULL;
