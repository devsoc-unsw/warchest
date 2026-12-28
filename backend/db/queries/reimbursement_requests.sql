-- name: GetReimbursementRequestByID :one
SELECT * FROM reimbursement_requests
WHERE id = $1 LIMIT 1;

-- name: ListReimbursementRequests :many
SELECT * FROM reimbursement_requests
WHERE is_active
ORDER BY id;

-- name: ListReimbursementRequestsByRequesterID :many
SELECT * FROM reimbursement_requests
WHERE requester_id = $1 AND is_active
ORDER BY id;

-- name: CreateReimbursementRequest :one
INSERT INTO reimbursement_requests (
    requester_id
) VALUES (
    $1
)
RETURNING *;

-- name: UpdateReimbursementRequest :one
UPDATE reimbursement_requests
SET
    status = $2,
    comments = $3,
    is_active = $4,
    updated_at = NOW()
WHERE id = $1 AND updated_at = $5
RETURNING *;

-- name: ArchiveReimbursementRequest :exec
UPDATE reimbursement_requests
SET
    is_active = FALSE,
    updated_at = NOW()
WHERE id = $1;
