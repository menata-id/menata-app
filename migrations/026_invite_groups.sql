-- +goose Up
-- An invitation may also say which Groups its acceptance joins: a record's manager invites someone to that record's team
-- (membership:). workspace_invited marks an invitation a Workspace admin made, which outlives the teams it names.
ALTER TABLE pending_invites ADD COLUMN IF NOT EXISTS groups TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE pending_invites ADD COLUMN IF NOT EXISTS workspace_invited BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE pending_invites DROP COLUMN IF EXISTS groups;
ALTER TABLE pending_invites DROP COLUMN IF EXISTS workspace_invited;
