ALTER TABLE channel_purges
    ADD COLUMN cron TEXT NOT NULL DEFAULT '';

ALTER TABLE channel_purges
    DROP CONSTRAINT channel_purges_interval;

ALTER TABLE channel_purges
    ADD CONSTRAINT channel_purges_interval CHECK (interval_seconds BETWEEN 60 AND 2592000);

ALTER TABLE channel_purges
    ADD CONSTRAINT channel_purges_cron CHECK (char_length(cron) <= 256);
