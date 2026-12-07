-- Релиз — третье число версии ПО: «ЗУП 3.1.25» = мажор 3, минор 1, релиз 25 (FR-PT-7, решение 71).
-- Уже заведённые версии получают релиз 0: «3.1» становится «3.1.0», порядок версий не меняется.
-- Миграция только добавляет данные и ослабляет уникальность, поэтому на стендах с данными безопасна.

ALTER TABLE software_versions ADD COLUMN IF NOT EXISTS release smallint NOT NULL DEFAULT 0;
ALTER TABLE software_versions DROP CONSTRAINT IF EXISTS software_versions_release_ck;
ALTER TABLE software_versions ADD CONSTRAINT software_versions_release_ck CHECK (release >= 0 AND release < 10000);

-- Уникальна тройка номеров в пределах ПО (было — пара мажор, минор).
ALTER TABLE software_versions DROP CONSTRAINT IF EXISTS software_versions_software_id_major_minor_key;
ALTER TABLE software_versions DROP CONSTRAINT IF EXISTS software_versions_number_uq;
ALTER TABLE software_versions ADD CONSTRAINT software_versions_number_uq UNIQUE (software_id, major, minor, release);

-- Сравнимый номер версии: major·10⁸ + minor·10⁴ + release. Три числа не помещаются в integer,
-- поэтому вычисляемый столбец пересоздаётся как bigint (на него не ссылаются ни ключи, ни индексы).
ALTER TABLE software_versions DROP COLUMN IF EXISTS sort_key;
ALTER TABLE software_versions ADD COLUMN sort_key bigint
    GENERATED ALWAYS AS (major::bigint * 100000000 + minor::bigint * 10000 + release) STORED;
