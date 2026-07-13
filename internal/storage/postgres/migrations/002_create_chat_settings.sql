CREATE TABLE chat_settings (
    chat_id bigint PRIMARY KEY,
    pinned_message_id integer NOT NULL CHECK (pinned_message_id > 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);
