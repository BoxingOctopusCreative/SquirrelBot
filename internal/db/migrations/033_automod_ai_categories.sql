ALTER TABLE automod_configs
    ADD COLUMN ignored_ai_categories JSONB NOT NULL DEFAULT '[]'::jsonb;
