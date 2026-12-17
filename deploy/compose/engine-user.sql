-- The engine's own database user, boldly_engine: it owns nothing, so it can only do what the migrations grant it
-- (e.g. add audit records but never change them, ADR 0007). Run as the owner, boldly, before the migrations, by
-- task db:migrate and by the tests (engine/internal/testdb), with the password as a psql variable:
--   psql -v password=… -f engine-user.sql
-- Safe to run again: it creates the user only if missing, and always sets the password.
-- Users belong to the whole Postgres server, not to one database, so a demo reset leaves this user alone (ADR 0014).

-- \gexec runs the text the query returns as a statement; format(%L) quotes the password safely.
SELECT 'CREATE ROLE boldly_engine LOGIN'
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'boldly_engine') \gexec
SELECT format('ALTER ROLE boldly_engine PASSWORD %L', :'password') \gexec
