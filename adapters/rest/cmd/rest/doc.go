// Command rest runs the Boldly REST adapter: the public REST API, described in adapters/rest/openapi.yaml. It holds
// no data and no business rules: for every request it asks the engine over Connect and translates the answer
// (ADR 0001). openapi.yaml describes the same data as proto/boldly/catalog/v1/catalog.proto, in REST form.
//
// Start it with `task rest:run`, or run the built program directly. It takes no command-line flags: it is configured
// only through BOLDLY_REST_* environment variables, listed with their defaults in the README "Configuration" table
// (ADR 0008). It refuses to start, listing every problem, if a setting is wrong.
//
// It writes JSON log lines to stdout (ADR 0007) and stops cleanly on Ctrl+C (SIGINT) or SIGTERM: it accepts no new
// requests and lets requests in progress finish for at most 10 seconds.
package main
