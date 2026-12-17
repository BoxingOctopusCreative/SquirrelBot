-- Where the review post is, so the dashboard can read and decide it.
-- The answers stay on that Discord message and are not copied here.
ALTER TABLE gate_members
    ADD COLUMN review_channel_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN review_message_id TEXT NOT NULL DEFAULT '';
