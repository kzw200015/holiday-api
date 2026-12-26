-- +goose Up
CREATE TABLE holiday_days (
    date       DATE    PRIMARY KEY,
    is_off_day BOOLEAN NOT NULL,
    name       TEXT    NOT NULL
);

-- +goose Down
DROP TABLE holiday_days;
