-- name: GetMember :one
SELECT * FROM members
WHERE id = ?;

-- name: CreateMember :one
INSERT INTO members (id, joined_at)
VALUES (?, ?)
ON CONFLICT (id) DO UPDATE SET joined_at = excluded.joined_at
RETURNING *;

-- name: DeleteMember :exec
DELETE FROM members
WHERE id = ?;
