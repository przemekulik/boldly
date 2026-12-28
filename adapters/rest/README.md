# REST adapter

For developers and API users: what the REST adapter does, its API, and how to run and test only this adapter.
Back to [all pages](../../docs/README.md).

The REST adapter offers the engine as a REST API. It keeps no data and makes no business decisions: for every
request it asks the engine and translates the answer ([How Boldly works](../../docs/concepts/how-it-works.md)).

## Its API
[openapi.yaml](openapi.yaml) describes the whole API (OpenAPI 3.0). The running adapter also serves it at
`GET /v1/openapi.yaml`, so tools can fetch it.

| Request | Answer |
|---|---|
| `GET /v1/voyages` | One page of voyages; `pageSize` and `pageToken` choose the page |
| `GET /v1/voyages/{id}` | One voyage, with its starship's cabin classes and the treks at each port call |
| `GET /v1/voyages/{id}/availability` | Cabins left per cabin class and places left per trek, by ID (names are in the voyage) |
| `GET /v1/voyages/{id}/prices` | What each cabin class and trek costs, in CRD, EUR and USD; amounts are in hundredths |
| `POST /v1/holds` | Holds cabins, and places on treks, for the customer for a while, at today's prices in the asked `currency` (201); needs `Boldly-Customer-Id` and `Idempotency-Key` |
| `GET /v1/holds/{id}` | One hold of the customer, with its status (active, expired, confirmed); needs `Boldly-Customer-Id` |
| `POST /v1/bookings` | Confirms a hold: makes a booking for the named travellers, at the hold's prices (201); needs the same two headers |
| `GET /v1/bookings/{reference}` | One booking of the customer, also a cancelled one, with its prices and total; needs `Boldly-Customer-Id` |
| `PUT /v1/bookings/{reference}/cancellation` | Cancels a booking and puts its cabins and trek places back on sale (200); needs `Boldly-Customer-Id` |

Until sign-in exists, the customer is whatever `Boldly-Customer-Id` says, unchecked
([#20](https://github.com/przemekulik/boldly/issues/20)). The adapter passes it to the engine with
`Boldly-Via: rest`. A retry with the same `Idempotency-Key` and body gets the first hold or booking again;
cancelling can be repeated without a key.

Voyages come in the language `Accept-Language` asks for, English or Polish; anything else gives English. The answer
names its language in `Content-Language` ([ADR 0021](../../docs/adr/0021-languages.md)).

Answers that need a customer say `Cache-Control: no-store`, so no cache keeps personal data
([ADR 0005](../../docs/adr/0005-protobuf-contract.md)).

Not part of the API: `GET /readyz` and `GET /livez` answer compose and, later, Kubernetes; both are 200 while the
adapter runs, even when the engine is down ([ADR 0015](../../docs/adr/0015-health-checks.md)).

Errors come as Problem Details: JSON with `title`, `status` and `detail`.
Every request is checked against `openapi.yaml` before it reaches the engine, so the contract's rules (e.g.
`pageSize` at least 0) are enforced and errors use the API's own names.

| Status | When |
|---|---|
| 400 | An input breaks a rule of the contract; `detail` says which |
| 401 | No customer, or one that doesn't exist |
| 404 | No such address, no such voyage, or no such hold or booking of this customer |
| 405 | The address exists, but not with this method; `Allow` lists the methods it has |
| 408 | The request took longer than 15 seconds to arrive |
| 409 | Valid, but the current state doesn't allow it: too few cabins or trek places left, the hold has expired or is already confirmed, or the voyage can no longer be booked or has departed |
| 413 | The request body is larger than 1 MB |
| 422 | The `Idempotency-Key` was already used for a different request |
| 500 | Something broke on our side; no details |
| 503 / 504 | The engine can't be reached / answered too late; try again later with the same request, because the first one may have gone through |

## What is where
| Path | What |
|---|---|
| `openapi.yaml` | The API's contract |
| `oapi-codegen.yaml` | How Go code is generated from `openapi.yaml` |
| `internal/api/` | Generated: Go code from `openapi.yaml` |
| `cmd/rest/` | The program: settings, routing, asking the engine, translating its answers |

## Run and test only this adapter
| Task | What it does |
|---|---|
| `task rest:up` | Build it and start it in Docker on 127.0.0.1:8081 (starts the engine in Docker first) |
| `task rest:stop` | Stop it in Docker |
| `task rest:run` | Run it from source on 127.0.0.1:8081 (stop it in Docker first); it asks the engine on 127.0.0.1:8080, in Docker or run from source |
| `task rest:test` | All its tests (they use a fake engine, so no Docker) |
| `task rest:lint` | Check `openapi.yaml` and its Go code |
| `task rest:gen` | Generate Go code again after `openapi.yaml` changed |

Its image is built by the shared Go recipe, [deploy/docker/go.Dockerfile](../../deploy/docker/go.Dockerfile)
([ADR 0011](../../docs/adr/0011-container-images.md)).

Its settings are the `BOLDLY_REST_*` rows in [Configuration](../../docs/reference/configuration.md).
