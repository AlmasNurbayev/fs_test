-- Табельный номер уникален среди сотрудников одного клиента (FR-CL-4, FR-CL-7, решение 70).
-- Жёсткая защита от дублей при повторной загрузке списка; совпадение ФИО проверяет сервис
-- и решает пользователь. Пустой номер (NULL) не ограничен.
--
-- Если у клиента уже есть два сотрудника с одинаковым номером, индекс не создастся
-- и миграция остановится с ошибкой «could not create unique index ... is duplicated».
-- Найти такие записи до наката:
--   SELECT client_id, personnel_no, count(*) FROM examinees
--   WHERE personnel_no IS NOT NULL GROUP BY 1, 2 HAVING count(*) > 1;
CREATE UNIQUE INDEX IF NOT EXISTS examinees_client_personnel_no_uq
    ON examinees (client_id, personnel_no)
    WHERE personnel_no IS NOT NULL;
