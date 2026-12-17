-- Customers: the accounts that make and pay for bookings. Terms follow docs/glossary.md (personal data, ADR 0007).

-- +goose Up

-- Names only in phase 2. The two name fields match Keycloak's firstName/lastName (and the sign-in claims
-- given_name/family_name), so phase 6 can copy customers to Keycloak one to one.
-- shortcut: the table may be replaced by, or linked to, Keycloak users in phase 6 (#19).
CREATE TABLE customer (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    -- Required and never empty: a customer must be addressable (UI, emails, the AI concierge).
    given_name  text NOT NULL CHECK (given_name <> ''),
    -- Optional, for single-name peoples. "No family name" is always NULL, never '', so there is one way to say it.
    family_name text CHECK (family_name <> ''),
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE customer;
