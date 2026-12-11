CREATE TABLE librechat_conversations (
    owner_id text NOT NULL,
    conversation_id uuid NOT NULL,
    session_id uuid NOT NULL UNIQUE REFERENCES chat_sessions(id) ON DELETE CASCADE,
    PRIMARY KEY (owner_id, conversation_id)
);

CREATE TABLE librechat_turns (
    owner_id text NOT NULL,
    conversation_id uuid NOT NULL,
    turn_id uuid NOT NULL,
    request_id uuid NOT NULL REFERENCES chat_requests(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, conversation_id, turn_id),
    FOREIGN KEY (owner_id, conversation_id)
        REFERENCES librechat_conversations(owner_id, conversation_id) ON DELETE CASCADE
);
