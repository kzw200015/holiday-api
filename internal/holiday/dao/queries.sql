-- name: GetHolidayDay :one
SELECT date, is_off_day, name
FROM holiday_days
WHERE date = $1;

-- name: HasHolidayDaysInRange :one
SELECT EXISTS (
    SELECT 1
    FROM holiday_days
    WHERE date >= @start_date AND date < @end_date
);

-- name: DeleteHolidayDaysInRange :exec
DELETE FROM holiday_days
WHERE date >= @start_date AND date < @end_date;

-- name: InsertHolidayDays :exec
INSERT INTO holiday_days (date, is_off_day, name)
SELECT unnest(@dates::date[]),
       unnest(@is_off_days::boolean[]),
       unnest(@names::text[]);
