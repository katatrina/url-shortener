-- +goose Up
CREATE TABLE links (
    id              uuid PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    slug            text        NOT NULL,
    destination_url text        NOT NULL,
    title           text        NOT NULL DEFAULT '',
    is_custom_slug  boolean     NOT NULL DEFAULT FALSE,
    blocked_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX links_slug_lower_key ON links (lower(slug));

-- +goose Down
DROP TABLE links;