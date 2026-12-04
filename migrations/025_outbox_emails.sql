-- +goose Up
-- 025_outbox_emails.sql
-- Every email the runtime sends is first a row here, written in the caller's transaction when it has one, and sent by a worker
-- (internal/outbox): an email must not be lost because the one SMTP relay was down, slow, or rate-limiting at that moment, or because
-- the process restarted between the write and the send. A claim moves next_attempt_at forward by a lease, so a worker that dies mid-send
-- leaves the row to be taken again (at least once, never zero); a failure moves it by a backoff; the last failure marks it `failed`.
-- workspace_id is not a foreign key: some mail (a registration's verification) belongs to no Workspace yet, and a deleted Workspace's
-- queued mail should still go. It is what the worker shares the relay fairly by.
CREATE TABLE IF NOT EXISTS outbox_emails (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    TEXT NOT NULL DEFAULT '',
    recipient       TEXT NOT NULL,
    subject         TEXT NOT NULL,
    body            TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending',
    attempts        INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT NOT NULL DEFAULT '',
    dedupe_key      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at         TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS outbox_emails_due ON outbox_emails (next_attempt_at) WHERE status = 'pending';
CREATE UNIQUE INDEX IF NOT EXISTS outbox_emails_dedupe ON outbox_emails (dedupe_key) WHERE dedupe_key IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS outbox_emails;
