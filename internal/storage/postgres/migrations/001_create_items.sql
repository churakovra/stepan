CREATE TABLE items (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    chat_id bigint NOT NULL,
    text text NOT NULL CHECK (length(btrim(text)) > 0),
    category text NOT NULL,
    author_id bigint NOT NULL,
    author_name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX items_chat_id_created_at_idx ON items (chat_id, created_at, id);
