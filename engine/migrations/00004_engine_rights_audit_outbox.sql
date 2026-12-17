-- What the engine's own database user (boldly_engine) may do, and the audit and outbox tables.
-- The user is created outside the migrations (deploy/compose/engine-user.sql); here it only gets its rights.
-- From now on every migration grants the rights on its own tables: a forgotten grant fails loudly in the tests
-- ("permission denied") instead of quietly giving a table more rights than it should have.

-- +goose Up

-- The schema itself: needed to see any table in it. (A schema made by demo:reset doesn't give this to everyone.)
GRANT USAGE ON SCHEMA public TO boldly_engine;

-- The tables of migrations 00001-00003, which came before this user: the engine reads and changes them freely.
GRANT SELECT, INSERT, UPDATE, DELETE
    ON starship, destination, voyage, port_call, cabin_class, cabin_inventory, customer
    TO boldly_engine;

-- Audit (ADR 0007): one record per business action, written in the same transaction as the change.
-- actor and authorized_by hold placeholders until real identities arrive in phase 6.
CREATE TABLE audit_record (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    time          timestamptz NOT NULL DEFAULT now(),
    action        text NOT NULL, -- e.g. booking.cancel
    actor         text NOT NULL, -- who did it, e.g. client:ai-concierge
    authorized_by text NOT NULL, -- whose rights it used, e.g. customer:4f1c…
    target        text NOT NULL, -- type and id, never contents, e.g. booking:BLD-7Q4K2
    via           text NOT NULL, -- the adapter the request came through: rest, graphql, mcp, …
    trace_id      text NOT NULL  -- links the record to the request's log lines
);
-- Append-only: the engine may add records, never read, change or delete them.
GRANT INSERT ON audit_record TO boldly_engine;

-- Outbox (ADR 0013): one row per event, written in the same transaction as the change; nothing reads it until
-- phase 8, which publishes the rows as CloudEvents and decides what the publisher may do with them.
CREATE TABLE outbox (
    id      uuid PRIMARY KEY DEFAULT uuidv7(), -- the event's id: subscribers use it to skip duplicates
    type    text NOT NULL,                      -- glossary noun + past-tense verb, e.g. hold.placed
    subject text NOT NULL,                      -- what it is about, e.g. hold:0193…
    time    timestamptz NOT NULL DEFAULT now(),
    data    jsonb NOT NULL                      -- the event's content
);
GRANT INSERT ON outbox TO boldly_engine;

-- +goose Down
DROP TABLE outbox;
DROP TABLE audit_record;
REVOKE SELECT, INSERT, UPDATE, DELETE
    ON starship, destination, voyage, port_call, cabin_class, cabin_inventory, customer
    FROM boldly_engine;
REVOKE USAGE ON SCHEMA public FROM boldly_engine;
