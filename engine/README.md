# Engine

For developers: what the engine does, and how to run and test only the engine. Back to [all pages](../docs/README.md).

The engine holds all of Boldly's business logic and is the only program that uses the database. Other programs
(the adapters) ask it over Connect ([How Boldly works](../docs/concepts/how-it-works.md)).

## Its contract
The `.proto` files in [proto/boldly/](../proto/boldly/) describe everything the engine offers, one folder per area.
Today:
- [catalog](../proto/boldly/catalog/v1/catalog.proto): `ListVoyages` (one page of voyages) and `GetVoyage` (one
  voyage by its ID), each with its starship's cabin classes and its treks;
- [inventory](../proto/boldly/inventory/v1/inventory.proto): `GetVoyageAvailability` (cabins left per
  cabin class and places left per trek), `PlaceHold` (claims cabins and trek places for a customer for a while) and
  `GetHold` (shows a hold to its customer);
- [pricing](../proto/boldly/pricing/v1/pricing.proto): `GetVoyagePrices` (what each cabin class and trek of a voyage
  costs, in every currency);
- [booking](../proto/boldly/booking/v1/booking.proto): `ConfirmHold` (turns a hold into a booking),
  `CancelBooking` (ends one and puts what it had back on sale) and `GetBooking` (shows one to its customer).

In the background, it releases expired holds every 30 seconds
([ADR 0012](../docs/adr/0012-booking-core.md)).

Every change, and every read of a hold or booking, adds an audit record
([ADR 0007](../docs/adr/0007-logging-and-audit.md)). Every change to a hold or booking also adds an event, which nothing
publishes before phase 8 ([ADR 0013](../docs/adr/0013-events-outbox.md)). A request may have at most 1 MB and must
arrive within 15 seconds.

Beside it, `GET /readyz` (200 when PostgreSQL answers, else 503) and `GET /livez` (200 while it runs) answer
compose and, later, Kubernetes ([ADR 0015](../docs/adr/0015-health-checks.md)).

## What is where
| Path | What |
|---|---|
| `cmd/engine/` | The program: start-up, settings, stopping cleanly |
| `internal/catalog/` | The catalog: voyages, starships, cabin classes, destinations ([glossary](../docs/glossary.md)) |
| `internal/inventory/` | Inventory: cabins left per voyage and cabin class, places left per trek; placing holds and releasing expired ones |
| `internal/pricing/` | Pricing: fares and trek prices in CRD, EUR and USD |
| `internal/booking/` | Bookings: confirming a hold, cancelling, and their cabins, treks, prices and travellers (personal data) |
| `internal/customer/` | Customers: the accounts that make and pay for bookings (personal data) |
| `internal/audit/` | Writes audit records |
| `internal/outbox/` | Writes events to the outbox table |
| `internal/rpcerr/` | Error answers to engine calls, the same in every module |
| `internal/gsd/` | Galactic Standard Date, the story's date format |
| `internal/db/` | Generated: Go code for the SQL queries |
| `internal/testdb/` | Tests only: a throw-away PostgreSQL in Docker |
| `migrations/` | The tables, one numbered SQL file per change |
| `queries/` | The SQL queries the engine runs |
| `seeds/` | The demo data, one file per scenario pack; every other pack adds to `baseline.sql` ([ADR 0014](../docs/adr/0014-demo-reset.md)) |

## Run and test only the engine
| Task | What it does |
|---|---|
| `task engine:up` | Build it and start it in Docker on 127.0.0.1:8080 (starts PostgreSQL first) |
| `task engine:stop` | Stop it in Docker |
| `task engine:run` | Run it from source on 127.0.0.1:8080 (needs `task stack:up`; stop it in Docker first) |
| `task engine:test` | All its tests (Docker must be running) |
| `task engine:test-quick` | Its tests that need no Docker |
| `task engine:lint` | Check its Go code |

Its image is built by the shared Go recipe, [deploy/docker/go.Dockerfile](../deploy/docker/go.Dockerfile)
([ADR 0011](../docs/adr/0011-container-images.md)).

Its settings are the `BOLDLY_ENGINE_*` rows in [Configuration](../docs/reference/configuration.md).
