-- +goose Up
CREATE TYPE reimbursement_request_status AS ENUM (
    'draft',
    'committed',
    'brushup',
    'approved',
    'expensed',
    'failed'
);

CREATE TABLE reimbursement_requests (
    id BIGSERIAL PRIMARY KEY,
    requester_id BIGINT NOT NULL,
    status reimbursement_request_status NOT NULL DEFAULT 'draft',
    comments TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX reimbursement_requests_requester_id_idx
    ON reimbursement_requests (requester_id) WHERE is_active;

-- +goose Down
DROP TABLE reimbursement_requests;
DROP TYPE reimbursement_request_status;
