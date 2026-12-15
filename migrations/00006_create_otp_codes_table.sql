-- +goose Up
CREATE TABLE otp_codes (
    ticket     text        PRIMARY KEY,
    recipient  text        NOT NULL,
    purpose    text        NOT NULL,
    code       text        NOT NULL,
    attempts   int         NOT NULL DEFAULT 0,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE otp_codes;
