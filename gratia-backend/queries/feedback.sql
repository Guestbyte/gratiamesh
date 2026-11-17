-- name: UpsertMessageFeedback :one
INSERT INTO gratia.feedback (user_id, message_id, rating, comment)
VALUES ($1, $2, $3, sqlc.narg('comment'))
ON CONFLICT (user_id, message_id) WHERE message_id IS NOT NULL
DO UPDATE SET
    rating = EXCLUDED.rating,
    comment = EXCLUDED.comment,
    created_at = now()
RETURNING *;

-- name: DeleteMessageFeedback :exec
DELETE FROM gratia.feedback
WHERE user_id = $1 AND message_id = $2;

-- name: GetMessageFeedback :one
SELECT * FROM gratia.feedback
WHERE user_id = $1 AND message_id = $2;

-- name: ListFeedbackByUserAndMessageIDs :many
SELECT * FROM gratia.feedback
WHERE user_id = @user_id AND message_id = ANY(@message_ids::uuid[]);
