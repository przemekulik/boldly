// Command engine runs the Boldly engine: all business logic, served over Connect.
//
// Start it with `task engine:run` (which also points it at the local database), or run the built program
// directly. It takes no command-line flags: it is configured only through BOLDLY_ENGINE_* environment variables,
// listed with their defaults in the README "Configuration" table (ADR 0008). It refuses to start, listing every
// problem, if a setting is wrong.
//
// It writes JSON log lines to stdout (ADR 0007) and stops cleanly on Ctrl+C (SIGINT) or SIGTERM: it accepts no new
// requests, lets requests in progress finish for at most 10 seconds, then closes its database connections.
package main
