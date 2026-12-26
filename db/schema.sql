-- 由 go run ./cmd/dev schema 根据 db/migrations 生成，不要手改。表结构以迁移为准，这里只用来查看。

CREATE TABLE public.holiday_days (
    date date NOT NULL,
    is_off_day boolean NOT NULL,
    name text NOT NULL
);

CREATE SEQUENCE public.lease_tokens
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

CREATE TABLE public.leases (
    key text NOT NULL,
    token bigint NOT NULL,
    expires_at timestamp with time zone NOT NULL
);

ALTER TABLE ONLY public.holiday_days
    ADD CONSTRAINT holiday_days_pkey PRIMARY KEY (date);

ALTER TABLE ONLY public.leases
    ADD CONSTRAINT leases_pkey PRIMARY KEY (key);
