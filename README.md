# Boldly

**Boldly — expeditions to the frontier.** A fictional company that runs expedition cruises to the edge of known space.
It exists to show API management and AI gateways in "before/after" demos, without tying them to one vendor.

```
client  ──►  adapter (REST; later GraphQL, MCP, …)  ──►  engine  ──►  PostgreSQL
```

The **engine** holds all business logic and the data. Each **adapter** offers the engine in one API style.
[How Boldly works](docs/concepts/how-it-works.md) explains the programs and how a request travels through them.

> Status: Phase 1 (walking skeleton) is in progress: the engine and the REST adapter work.
> Next: running everything in containers (compose) and CI. See the [plan](docs/PLAN.md).

## Quick start
Your machine needs Docker and mise first: see [Set up your machine](docs/start/setup.md).

For now, this runs each program straight from its source code, one terminal per program: Boldly is still being
built, and this is the simplest way to see changes at once. It will change twice: next, every program runs in a
container and one `task up` starts everything; later (phase 4), demos run on Kubernetes. See the [plan](docs/PLAN.md).

```sh
mise install          # install the tools at their pinned versions
task up               # start PostgreSQL and load the demo data
task engine:run       # run the engine (keeps running)
```

In a second terminal:
```sh
task rest:run         # run the REST adapter (keeps running)
```

In a third terminal:
```sh
curl -s 'localhost:8081/v1/voyages?pageSize=2'
```

You get two voyages as JSON. Stop the engine and the adapter with Ctrl+C.

## Where to go next
All pages are listed in [docs/README.md](docs/README.md). The most used:
- [Every task](docs/reference/tasks.md): including stopping PostgreSQL and resetting the demo data
- [Working on the code](docs/guides/develop.md): tests, checks, generated code
- [Every setting](docs/reference/configuration.md)
- The programs: [engine](engine/README.md), [REST adapter](adapters/rest/README.md)
