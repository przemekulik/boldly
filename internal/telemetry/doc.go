// Package telemetry holds what every Boldly Go program reports about itself, the same way in each program
// (ADR 0007): JSON log lines, a trace id per request, and one access line per request.
//
// Words used in this package:
//   - ctx (a context.Context): a small bag of values that travels with one request through every function that
//     handles it. Here it carries the request's trace.
//   - trace: one request's journey through all programs, named by its trace id. A span is one step of that
//     journey (e.g. "the engine read the database"); the standard needs a span id, but we don't record spans yet.
package telemetry
