# Reimbursement Requests

## Overview

A **Reimbursement Request** groups one or more approved `line_items` (`pr_approved`) to be reimbursed together as a single unit.

- **No partial reimbursements:** Each line item belongs to at most one reimbursement request (`line_items.reimbursement_request_id`). Submitting, approving, brushing up, or rejecting a reimbursement request transitions all of its attached line items together.
- **Line items live in `line_items`:** The `reimbursement_requests` table does not store an array of line items; fetch them via `GET /reimbursement-requests/:reimbID/line-items`.

---

## Database Schema

Defined in `backend/db/migrations/00005_create_reimbursement_requests.sql`:

| Column | Type | Notes |
| --- | --- | --- |
| `id` | `BIGSERIAL PRIMARY KEY` | |
| `requester_id` | `BIGINT NOT NULL` | Indexed (`reimbursement_requests_requester_id_idx` where `is_active`) |
| `status` | `reimbursement_request_status` | Default `'draft'` |
| `comments` | `TEXT` | Populated by treasurer on `brushup` |
| `is_active` | `BOOLEAN NOT NULL` | Soft-delete flag, default `TRUE` |
| `created_at` | `TIMESTAMPTZ NOT NULL` | Default `NOW()` |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | Used for optimistic concurrency checks |

---

## State Machine

| Status | Meaning | Attached Line Items Status |
| --- | --- | --- |
| `draft` | Work in progress; line items can be added/removed | `reimb_draft` |
| `committed` | Submitted for treasurer review (requires ≥1 line item with actuals filled) | `reimb_pending` |
| `brushup` | Returned by treasurer with `comments`; requester can edit/add/remove items and re-submit | `reimb_draft` |
| `approved` | Approved by treasurer, awaiting payout | `reimb_approved` |
| `expensed` | Paid out by treasurer (terminal) | `reimb_approved` |
| `failed` | Rejected by treasurer (terminal) | `reimb_rejected` |

### Allowed Transitions
- `draft` → `committed` (`Submit`)
- `committed` → `brushup` (`BrushUp`, requires non-empty `comments`)
- `brushup` → `committed` (`Submit`)
- `committed` → `approved` (`Approve`)
- `committed` → `failed` (`Reject`)
- `approved` → `expensed` (`MarkExpensed`)
- `draft` / `brushup` → archived (`Archive`, detaches all attached line items back to `pr_approved`)

---

## HTTP API

Base path: `/reimbursement-requests`

| Method | Path | Description | Request Body |
| --- | --- | --- | --- |
| `POST` | `/reimbursement-requests` | Create a new draft reimbursement request | `{"requester_id": 1}` |
| `GET` | `/reimbursement-requests` | List active reimbursement requests (optional `?requester_id=<id>`) | — |
| `GET` | `/reimbursement-requests/:id` | Get a reimbursement request by ID | — |
| `DELETE` | `/reimbursement-requests/:id` | Archive a `draft` or `brushup` reimbursement request (detaches line items) | — |
| `POST` | `/reimbursement-requests/:id/line-items/:lineItemID` | Attach a `pr_approved` line item (moves it to `reimb_draft`) | — |
| `DELETE` | `/reimbursement-requests/:id/line-items/:lineItemID` | Detach a `reimb_draft` line item (moves it back to `pr_approved`) | — |
| `GET` | `/reimbursement-requests/:reimbID/line-items` | List active line items attached to a reimbursement request | — |
| `POST` | `/reimbursement-requests/:id/submit` | Submit (`draft`/`brushup` → `committed`) | — |
| `POST` | `/reimbursement-requests/:id/approve` | Approve (`committed` → `approved`) | — |
| `POST` | `/reimbursement-requests/:id/brushup` | Request changes (`committed` → `brushup`) | `{"comments": "..."}` |
| `POST` | `/reimbursement-requests/:id/reject` | Reject (`committed` → `failed`) | — |
| `POST` | `/reimbursement-requests/:id/expense` | Mark paid out (`approved` → `expensed`) | — |

### Response Shape
```json
{
  "id": 1,
  "requester_id": 7,
  "status": "draft",
  "comments": null,
  "is_active": true,
  "created_at": "2026-12-28T13:00:00Z",
  "updated_at": "2026-12-28T13:00:00Z"
}
```
