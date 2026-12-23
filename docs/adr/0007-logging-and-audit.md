# 0007: Logging and audit

- Status: accepted (amended 2026-11-26: `trace_id` following W3C Trace Context, to match the plan's trace propagation;
  amended 2026-12-23: the engine's own actions, such as releasing expired holds)
- Date: 2026-11-20

## Context
Different people read records of what Boldly did, for different reasons: developers chase bugs, operators watch
traffic, auditors need proof of who changed what, and the security team looks for misuse. One kind of log can't serve
them all: they differ in what they contain, whether a lost line matters, how long they are kept and who may read them.
Boldly also demos AI agents that act for a person, so the record of an action must show both who acted and with
whose rights.

Logs are also a common leak: they are copied to many places and kept for weeks, so anything written into them is
effectively shared with everyone who can read them.

## Decision

### 1. Four kinds, each for one reader
| Kind | Question it answers | Reader | Where it goes |
|---|---|---|---|
| application | What is the program doing, what went wrong inside it? | developers, operators | stdout |
| access | Which requests came in, and how did each end? | operators | stdout |
| security | Did a protection fire? | security team | stdout |
| audit | Who did what to which data, and when? | auditors, compliance | the database |

These are the kinds our own code writes. Other programs (Postgres, Keycloak) keep their own logs.

### 2. Where logs go
- Application, access and security lines: the program writes each line to **stdout and nothing else**.
  No log files, nothing sent over the network by our code. The platform collects stdout (Docker, Kubernetes, and
  from phase 5 a collector that ships it to Loki).
- Audit records go to the **database**, because a line on stdout can be lost and an audit record must not be.
- Tests capture log lines in memory, so they can check what was logged.

### 3. What a line looks like
- One **JSON object per line**, written with Go's `log/slog`.
- Every line has `time` (UTC), `level`, `kind` (`app`, `access` or `security`) and `msg`.
  Lines that belong to a request also have `trace_id`: the trace id of the W3C Trace Context standard, taken from
  the request's `traceparent` header, or created when there is none. Every program passes it on to the next, so the
  lines of all programs that handled one request share it (and, from phase 5, link to its trace).
- `msg` is a **fixed** short sentence; values go in their own fields
  (`"msg":"voyage not found","voyage_id":"…"`), so messages can be counted and grouped.
- Levels: DEBUG (developer detail, off by default), INFO (normal events), WARN (unusual, but handled),
  ERROR (something failed that should not have). The `BOLDLY_ENGINE_LOG_LEVEL` setting chooses the lowest level written
  (default `info`).

### 4. What never goes into a log
- **Secrets**: passwords, tokens, keys (e.g. `BOLDLY_ENGINE_DATABASE_URL` holds a password; the `Authorization` header holds a token).
- **Personal data**: names, emails, addresses, payment details. Log ids instead (`traveller_id`).
- **Whole request or response bodies, whole headers**: they can contain either of the above.
- **Rejected input as-is**: log *that* and *why* it was rejected, not its text.

How we keep to it: log ids, not data; every field in a line is chosen on purpose (allow-list, never "log
everything"); tests check the important cases, e.g. that a token sent with a request never appears in the output.

### 5. Audit
**Data classification.** Each kind of data has a class, written in a **Class** column of
[docs/glossary.md](../glossary.md):

| Class | Meaning | Examples |
|---|---|---|
| public | anyone may see it | voyage, starship, destination, trek, availability |
| internal | staff only, no personal data | dynamic pricing, partner agency |
| personal | identifies a person | customer, traveller, booking, hold |
| sensitive personal | extra harm if it leaks | travel document, species needs, payment details |

**What gets an audit record:**
1. every change, to data of any class;
2. every read of personal and sensitive personal data;
3. every action done for someone else (an agent acting with a person's rights), even a read of public data;
4. every admin action (e.g. giving someone a role).

Reads of public data by a person acting for themselves are not audited. A refused attempt is a security event (6),
not an audit record.

**One record per business action**, not per database row: "cancel booking BLD-7Q4K2" is one record however many rows
change.

**Fields** (all required):

| Field | Meaning |
|---|---|
| `time` | when, in UTC |
| `action` | fixed name made of glossary words, e.g. `booking.cancel`, `travel_document.read` |
| `actor` | who actually did it, e.g. `client:ai-concierge`, or `engine:hold-expiry` for the engine's own actions |
| `authorized_by` | whose rights the action used, e.g. `customer:4f1c…`. Equal to `actor` when people act for themselves. It does not mean anyone clicked "approve" |
| `target` | the record's type and id, never its contents, e.g. `booking:BLD-7Q4K2` |
| `via` | the adapter the request came through: `rest`, `graphql`, `mcp`, …; `engine` when there was no request |
| `trace_id` | links the record to the access and application lines of the same request, in every program |

**Each record names its fields from its own point of view.** A login token calls the person it is about the
`sub` (subject); in an action's record that person is `authorized_by`. The translation happens once, where the
identity enters the engine.

**Where `actor` and `authorized_by` come from:** the verified identity that the edge (the adapter or the gateway,
per `BOLDLY_<ADAPTER>_AUTH_MODE`) passes to the engine after checking the login token. Never from fields the client fills in.
The engine never sees tokens; how identity is passed is decided in the identity phase (phase 6).

**The engine's own actions** have no request and no person behind them, e.g. releasing a hold whose time is up
(ADR 0012). Their record names the engine task that acted: `actor` and `authorized_by` are both `engine:<task>`
(`engine:hold-expiry`), and `via` is `engine`. Naming the hold's customer instead would claim they did something
they didn't, and an audit record must say who actually acted.

**Protection:**
- The record is written **in the same transaction** as the change, so it exists only if the change happened.
- **Append-only**: the engine's database user may add audit records but never change or delete them.

### 6. Security events
The engine writes security events only for **its own refusals**, at level WARN, with a fixed `event` name and a
`reason`:

| Event | When | From |
|---|---|---|
| `input.rejected` | input fails the engine's validation (e.g. a made-up page token) | phase 1 |
| `access.denied` | a known person tries something they may not do | phase 6 |

A normal "not found" is not a security event.

Not in the engine, because they belong at the edge (adapters or gateway): checking login tokens (and logging failed
logins), the client's network address, checking requests against the API schema, counting, alerting and blocking.
A gateway checks the *shape* of requests; the engine still checks their *meaning*, because it can't assume a
gateway is in front of it.

## Consequences
- Each reader can filter their own kind (`kind`) from one stream, and every line of one request can be found by
  `trace_id`.
- Audit records can't be lost or rewritten, and they prove delegated actions (`actor` vs `authorized_by`).
- Logs hold ids, not personal data, so a person's data can be deleted from the database without searching logs.
- Phase 1 builds the JSON logs, `BOLDLY_ENGINE_LOG_LEVEL`, the access log with `trace_id`, and `input.rejected`.
  Audit records come in phase 2; `access.denied` and real identities in phase 6; shipping to Loki in phase 5.
- Until phase 6, `actor` and `authorized_by` hold placeholders.
- The engine's own actions have no request to link to, so their `trace_id` is all zeros until phase 5 gives each
  background round its own trace.
- The engine trusts that its callers have checked the login token. This is safe only while nobody else can reach
  the engine; east-west security (phase 12) enforces that.
- The access line uses OpenTelemetry's names where one exists (`http.request.method`, `url.path`,
  `http.response.status_code`), plus `duration_ms` and `trace_id`. It never holds the client's IP address, headers,
  bodies or the query string.
