// newLogger: the engine's logger, which writes JSON lines (ADR 0007).

package main

import (
	"io"
	"log/slog"
)

// newLogger returns a logger that writes one JSON object per line to w (stdout in the engine,
// memory in tests) and skips lines below level. level is the BOLDLY_ENGINE_LOG_LEVEL setting: debug, info,
// warn or error; empty means info.
//
// It adds no kind field: whoever uses it adds their own (kind=app, later kind=access),
// because a field added twice would appear twice in the line.
func newLogger(w io.Writer, level string) (*slog.Logger, error) {
	var minLevel slog.Level // the zero value of slog.Level is slog.LevelInfo

	// If level is empty, minLevel stays at its zero value (info). Otherwise, parse it.
	if level != "" {
		err := minLevel.UnmarshalText([]byte(level))
		// If the level is invalid, return an error. The caller (main) will log it and exit.
		if err != nil {
			return nil, err
		}
	}

	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       minLevel,
		ReplaceAttr: utcTime,
	})), nil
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
