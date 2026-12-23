# 0016: Demo scenarios

- Status: accepted (amended 2026-12-23: a scenario shows an API management problem, not a booking story)
- Date: 2026-12-18

## Context
Boldly exists to demo API management and AI gateways: what goes wrong when clients call an API directly, and what a
gateway changes. A story about booking (hold the last Flag Suite, show a second hold refused) shows that Boldly works,
but no gateway changes any of it.

The presenter sends one call, talks, shows the answer, and decides when to send the next; it is not one click that
runs everything. Presenters use different API client tools, and Boldly should not depend on any one of them.
Insomnia is ruled out: it belongs to Kong, which sells an API gateway, and Boldly stays neutral between gateway
vendors (ADR 0001).

The list of every call needs nothing extra: each API style is described in its own standard format, which client
tools import (`openapi.yaml` with working examples from the seed for REST, the `.proto` files for gRPC, later a
GraphQL schema, AsyncAPI for events, and MCP servers that describe themselves). Postman's converter turns
`openapi.yaml` into a collection, so that one is generated, not kept by hand. What no standard covers is the
**demo scenario**: which calls, in which order, with which values, to show which problem.

## Decision
1. **A demo scenario shows one API management problem, before and after.** Before: at most three steps, straight
   to Boldly, that make the problem visible, e.g. reading Elena's booking by only claiming to be Elena. A step is one
   call, or one burst of the same call when the problem is too many of them. After: the same steps through a gateway,
   with the problem solved. Data the calls need, such as that booking, is in the scenario pack, so nothing has to be
   prepared on stage.
2. **Each demo scenario has a document** that says what to show, in which order, and why it matters for the audience. It
   points to the calls below rather than repeating them in prose.
3. **Steps over HTTP are also written as curl commands** in that document (REST, GraphQL, SSE): curl needs no
   account or tool, and most API clients turn a pasted curl command into a request, so a presenter with any tool
   can follow. Styles curl can't call (gRPC, WebSocket, the broker's events) have no such fallback; they rely on
   the collections.
4. **The scenarios are also published as Postman collections**, the way an API team publishes them for its users:
   one folder per scenario, requests in the order they are shown, values from variables, and one environment file per
   place Boldly runs (the local stack first). Postman is the most widely used client and covers the most API styles. A
   scenario's calls may span more than one collection where Postman keeps styles apart (e.g. MCP requests in their
   own collection).
5. **The collections are files we export, in a folder we choose.** Postman's own git integration stays off: no
   tool writes its own files or folders into the repo.
6. **Scenarios run on scenario packs** (ADR 0014): they use the seed's fixed IDs, and each one starts from a
   `task demo:reset`.

## Consequences
- A scenario needs a gateway, so there is none before Boldly has something for a gateway to take over. The first comes
  with sign-in (phase 6), when the login check can move from the adapter to the gateway (ADR 0001).
- The "before" is the same for every gateway; the "after" is set up per gateway (phase 11).
- A presenter can use Postman, another client via curl, or a terminal; nobody needs an account to follow.
- A step over HTTP exists twice, as curl and in a collection; a change to the API means updating both. A
  collection is edited in Postman and exported again by hand.
- Whether Postman exports collections with gRPC, WebSocket or MCP requests as files must be checked hands-on
  before the first such scenario; its export page only describes Collection Format v2.1.
- A step that must repeat a value, such as an idempotency key for a retry, keeps it in a variable in the
  collection and in a shell variable in the curl steps.
- Each phase that adds an API style adds its steps to the scenarios that use it, in the same phase.
