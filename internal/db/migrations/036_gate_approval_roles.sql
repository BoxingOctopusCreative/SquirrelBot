ALTER TABLE role_gates
    ADD COLUMN assign_role_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN unassign_role_ids JSONB NOT NULL DEFAULT '[]'::jsonb;
