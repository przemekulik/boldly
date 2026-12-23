# Boldly

[![ci](https://github.com/przemekulik/boldly/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/przemekulik/boldly/actions/workflows/ci.yaml)
[![CodeQL](https://github.com/przemekulik/boldly/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/przemekulik/boldly/security/code-scanning)

**Boldly — expeditions to the frontier.** A fictional company that runs expedition cruises to the edge of known space.
It exists to show API management and AI gateways in "before/after" demos, without tying them to one vendor.

```
client  ──►  adapter (REST; later GraphQL, MCP, …)  ──►  engine  ──►  PostgreSQL
```

The **engine** holds all business logic and the data. Each **adapter** offers the engine in one API style.
[How Boldly works](docs/concepts/how-it-works.md) explains the programs and how a request travels through them.

> Status: Phases 1 and 2 are done. Through the REST API you can browse voyages, see what is free and what it costs, hold
> cabins and shore excursions, book them and cancel. There is no sign-in yet (phase 6), so run it on your own machine
> only. Next: phase 3, the public website. See the [plan](docs/PLAN.md).

## Quick start
Your machine needs Docker and mise first: see [Set up your machine](docs/start/setup.md).

```sh
mise install          # install the tools at their pinned versions
task up               # build and start everything in Docker, with the demo data
curl -s 'localhost:8081/v1/voyages?pageSize=2'
```

You get two voyages as JSON. `task down` stops everything and deletes the data. Each program runs in its own
container, built from your working copy; later (phase 4), demos run on Kubernetes. See the [plan](docs/PLAN.md).

## Where to go next
All pages are listed in [docs/README.md](docs/README.md). The most used:
- [Every task](docs/reference/tasks.md): including starting one program only and resetting the demo data
- [Working on the code](docs/guides/develop.md): running a program from its source code, tests, checks, generated
  code
- [Every setting](docs/reference/configuration.md)
- The programs: [engine](engine/README.md), [REST adapter](adapters/rest/README.md)
- [Contributing](CONTRIBUTING.md): how to help while the project is young
- [Security policy](SECURITY.md): how to report a security problem privately

## License
[Apache-2.0](LICENSE): free to use, change and share, also commercially; the license does not cover the name
"Boldly".
