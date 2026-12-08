-- +goose Up
CREATE TABLE agents (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL,
    description TEXT NOT NULL,
    harness TEXT NOT NULL,
    session_id TEXT,
    cwd TEXT,
    UNIQUE(harness, session_id)
);

INSERT INTO agents(name, role, description, harness, session_id, cwd)
VALUES
    ('user', 'user', '', 'system', NULL, NULL),
    ('telegram', 'telegram', '', 'system', NULL, NULL),
    ('arrow-codex', 'assistant', 'Встроенный агент Arrow на Codex', 'codex', NULL, NULL),
    ('arrow-claude', 'assistant', 'Встроенный агент Arrow на Claude', 'claude', NULL, NULL);

CREATE TABLE messages (
    uid TEXT PRIMARY KEY NOT NULL,
    sender_id INTEGER REFERENCES agents(id),
    source TEXT,
    type TEXT NOT NULL,
    text TEXT NOT NULL,
    sent_at TEXT NOT NULL,
    ack_at TEXT,
    timeout_at TEXT,
    request_id TEXT,
    parent_uid TEXT REFERENCES messages(uid)
);

CREATE TABLE inbox (
    message_id TEXT NOT NULL REFERENCES messages(uid),
    receiver_id INTEGER NOT NULL REFERENCES agents(id),
    delivery_state TEXT NOT NULL DEFAULT 'pending',
    attempted_at TEXT,
    received_at TEXT,
    responded_at TEXT,
    response_id TEXT UNIQUE REFERENCES messages(uid),
    PRIMARY KEY(message_id, receiver_id)
);

CREATE TABLE telegram (
    id INTEGER PRIMARY KEY,
    message_uid TEXT UNIQUE REFERENCES messages(uid),
    message_id INTEGER,
    next_offset INTEGER
);

INSERT INTO telegram(id, next_offset)
VALUES (0, 0);

CREATE INDEX idx_inbox_receiver_id_message_id ON inbox(receiver_id, message_id);
CREATE INDEX idx_messages_timeout_at_uid ON messages(timeout_at, uid) WHERE timeout_at IS NOT NULL;
CREATE INDEX idx_messages_sent_at_uid ON messages(sent_at, uid);
CREATE INDEX idx_messages_parent_uid ON messages(parent_uid);
CREATE INDEX idx_messages_request_id_sent_at_uid ON messages(request_id, sent_at, uid);
