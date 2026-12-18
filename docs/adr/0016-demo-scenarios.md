# 0016: Demo scenarios

- Status: proposed
- Date: 2026-12-18

## Context
A demo tells a story with API calls: browse voyages, hold the last Flag Suite, show a second hold refused. The
presenter sends one call, talks, shows the answer, and decides when to send the next; it is not one click that
runs everything. Presenters use different API client tools, and Boldly should not depend on any one of them.
Insomnia is ruled out: it belongs to Kong, which sells an API gateway, and Boldly stays neutral between gateway
vendors (ADR 0001).

The list of every call needs nothing extra: each API style is described in its own standard format, which client
tools import (`openapi.yaml` with working examples from the seed for REST, the `.proto` files for gRPC, later a
GraphQL schema, AsyncAPI for events, and MCP servers that describe themselves). Postman's converter turns
`openapi.yaml` into a collection, so that one is generated, not kept by hand. What no standard covers is the
**demo scenario**: which calls, in which order, with which values, to tell which story.

## Decision
1. **Each demo scenario has a document** that tells its story: what to show, in which order, and why it matters
   for the audience. It points to the calls below rather than repeating them in prose.
2. **Steps over HTTP are also written as curl commands** in that document (REST, GraphQL, SSE): curl needs no
   account or tool, and most API clients turn a pasted curl command into a request, so a presenter with any tool
   can follow. Styles curl can't call (gRPC, WebSocket, the broker's events) have no such fallback; they rely on
   the collections.
3. **The scenarios are also published as Postman collections**, the way an API team publishes them for its users:
   one folder per scenario, requests in story order, values from variables, and one environment file per place
   Boldly runs (the local stack first). Postman is the most widely used client and covers the most API styles. A
   scenario's calls may span more than one collection where Postman keeps styles apart (e.g. MCP requests in their
   own collection).
4. **The collections are files we export, in a folder we choose.** Postman's own git integration stays off: no
   tool writes its own files or folders into the repo.
5. **Scenarios run on scenario packs** (ADR 0014): they use the seed's fixed IDs, and each one starts from a
   `task demo:reset`.

## Consequences
- A presenter can use Postman, another client via curl, or a terminal; nobody needs an account to follow.
- A step over HTTP exists twice, as curl and in a collection; a change to the API means updating both. A
  collection is edited in Postman and exported again by hand.
- Whether Postman exports collections with gRPC, WebSocket or MCP requests as files must be checked hands-on
  before the first such scenario; its export page only describes Collection Format v2.1.
- A step that must repeat a value, such as an idempotency key for a retry, keeps it in a variable in the
  collection and in a shell variable in the curl steps.
- Each phase that adds an API style adds its steps to the scenarios that use it, in the same phase.
