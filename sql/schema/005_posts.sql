-- +goose Up
CREATE TABLE posts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at timestamp NOT NULL DEFAULT now(),
    updated_at timestamp NOT NULL DEFAULT now(),
    title TEXT,
    url TEXT UNIQUE,
    description TEXT,
    published_at timestamp NOT NULL DEFAULT now(),
    feed_id uuid NOT NULL,
    CONSTRAINT fk_feed
        FOREIGN KEY (feed_id)
        REFERENCES feed(id)
        ON DELETE CASCADE
);

-- +goose Down
DROP TABLE posts;
