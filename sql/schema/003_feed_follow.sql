-- +goose Up
CREATE TABLE feed_follows (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  created_at timestamp NOT NULL DEFAULT now(),
  user_id uuid NOT NULL,
  feed_id uuid NOT NULL,
  UNIQUE (user_id, feed_id),
  CONSTRAINT fk_user
    FOREIGN KEY (user_id)
    REFERENCES users(id)
    ON DELETE CASCADE,
  CONSTRAINT fk_feed
    FOREIGN KEY (feed_id)
    REFERENCES feed(id)
    ON DELETE CASCADE
);

-- +goose Down
DROP TABLE feed_follows;
