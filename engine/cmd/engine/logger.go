// newLogger: the engine's logger, which writes JSON lines (ADR 0007).

package main

import (
	"io"
	"log/slog"
)

// newLogger returns a logger that writes one JSON object per line to w (stdout in the engine,
// memory in tests) and skips lines below level. The level comes from the settings, where loadConfig has
// already checked it (config.go).
//
// It adds no kind field: whoever uses it adds their own (kind=app, later kind=access),
// because a field added twice would appear twice in the line.
func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: utcTime,
	}))
}

// --- Helpers ---

// utcTime writes every line's time in UTC (ADR 0007), whatever the machine's time zone.
// slog calls it for each field of each line, just before writing it.
func utcTime(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey && len(groups) == 0 {
		a.Value = slog.TimeValue(a.Value.Time().UTC())
	}
	return a
}
