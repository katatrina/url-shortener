-- +goose Up
-- Append-only click event
CREATE TABLE clicks (
    id            uuid PRIMARY KEY,
    link_id       uuid        NOT NULL REFERENCES links (id) ON DELETE CASCADE,
    clicked_at    timestamptz NOT NULL,
    ip_address    inet,
    referrer      text,
    referrer_host text,
    user_agent    text,
    country_code  text,
    is_bot        boolean     NOT NULL DEFAULT false
);

-- +goose Down
DROP TABLE clicks;