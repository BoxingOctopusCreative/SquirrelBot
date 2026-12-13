ALTER TABLE role_gates
    ADD COLUMN review_channel_id TEXT NOT NULL DEFAULT '';

ALTER TABLE gate_members DROP CONSTRAINT gate_members_status;
ALTER TABLE gate_members
    ADD CONSTRAINT gate_members_status CHECK (status IN ('pending', 'review', 'cleared', 'kicking', 'kicked', 'kick_failed', 'exempt', 'left'));
