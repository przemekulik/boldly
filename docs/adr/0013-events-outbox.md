# 0013: Events through an outbox

- Status: accepted
- Date: 2026-12-10

## Context
Other programs need to learn when something happens in Boldly: from phase 8 an `events` adapter publishes events
to a broker and to partners' webhooks, and a realtime adapter pushes live availability to browsers (ADR 0001).
If the engine saved a change and then sent its event as a second step, one could fail without the other: a booking
saved with no event, or an event about a booking that was rolled back. And a program that subscribes later can
only react to events that were ever sent.

## Decision
1. **Every meaningful change sends an event**, internal ones included (e.g. `customer.created`), not only the ones
   a demo needs today. Each phase that adds a change adds its event in the same phase.
2. **Events go through an outbox.** The engine writes each event as a row in an `outbox` table, in the same
   transaction as the change, so the change and its event exist together or not at all. A row holds what a
   CloudEvent needs later: an id, the type, the subject (e.g. `booking:BLD-7Q4K2`), the time and the data.
3. **Names are a glossary noun and a verb in the past tense:** `hold.placed`, `hold.released`,
   `booking.confirmed`, `booking.cancelled`. An event says what happened; an audit record (ADR 0007) says what
   someone did, so it uses the plain verb (`booking.cancel`).
4. **Until phase 8 nothing reads the outbox.** Phase 8 publishes its rows as CloudEvents through Watermill,
   documents them with AsyncAPI, and decides when published rows are deleted and which personal data an event may
   carry.

## Consequences
- No change can be lost to its subscribers, and no event announces a change that didn't happen.
- Every new change in the engine writes three things in one transaction: the change, its audit record and its
  event. Tests check all three.
- The outbox fills up unread until phase 8; a demo reset empties it.
- Publishing is at least once: a crash after sending but before marking a row sent sends it again, so subscribers
  must handle duplicates (by the event id).
