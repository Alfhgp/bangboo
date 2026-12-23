-- +goose Up
CREATE TABLE members (
    id         TEXT PRIMARY KEY,
    joined_at  TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE members;
