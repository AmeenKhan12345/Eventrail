ALTER TABLE api_keys
    ADD COLUMN name text NOT NULL DEFAULT '',
    ADD COLUMN created_by_user_id uuid REFERENCES users (id);
