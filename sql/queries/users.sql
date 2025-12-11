-- name: CreateUser :one
INSERT INTO users (id, created_at, updated_at, name)
VALUES (
    $1,
    $2,
    $3,
    $4
)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE name = $1;

-- name: ResetUser :exec
DELETE FROM users;

-- name: GetUsers :many
SELECT * FROM users;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetFeeds :many
SELECT * FROM feed;

-- name: CreateFeed :one
INSERT INTO feed (id, created_at, updated_at, name, url, user_id)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6
)
RETURNING *;

-- name: CreateFeedFollow :one
WITH inserted_feed_follow AS (INSERT INTO feed_follows (id, created_at, user_id, feed_id)
VALUES (
    $1,
    $2,
    $3,
    $4
)
RETURNING *)
SELECT inserted_feed_follow.*, users.name, feed.name FROM inserted_feed_follow 
JOIN users ON users.id = inserted_feed_follow.user_id
JOIN feed on feed.id = inserted_feed_follow.feed_id;

-- name: GetFeedByURL :one
SELECT * FROM feed WHERE url = $1;

-- name: GetFeedFollowsForUser :many
SELECT users.name AS user_name, feed.name AS feed_name FROM feed_follows 
JOIN users ON users.id = feed_follows.user_id
JOIN feed ON feed.id = feed_follows.feed_id
WHERE users.id = $1;

-- name: DeleteFeed :exec
DELETE FROM feed_follows WHERE $1 = feed_id and $2 = user_id;

-- name: MarkFeedFetched :one
UPDATE feed SET updated_at = $1, last_fetched_at = $2 WHERE id = $3 RETURNING *;

-- name: GetNextFeedToFetch :one
SELECT * from feed ORDER BY last_fetched_at NULLS FIRST LIMIT 1;

-- name: CreatePosts :one
INSERT INTO posts (id, created_at, updated_at, title, url, description, published_at, feed_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: GetUsersPosts :many
SELECT * FROM posts ORDER BY updated_at LIMIT $1;
