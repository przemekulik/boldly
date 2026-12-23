// The hold-expiry loop: the engine's background task that releases holds whose time is up (ADR 0012 rule 2).

package inventory

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// HoldExpiryInterval is how often the engine looks for expired holds, so also how much longer than its expiry a hold
// can block its cabins.
const HoldExpiryInterval = 30 * time.Second

// releaseTimeout is how long releasing one hold may take. It keeps a stuck database from blocking shutdown.
const releaseTimeout = 5 * time.Second

// RunHoldExpiry releases expired holds every interval, until ctx flips to "stop". It returns only then, so start it
// in a goroutine. A release in progress is finished first: the caller must wait for RunHoldExpiry to return before
// closing pool.
func RunHoldExpiry(ctx context.Context, pool *pgxpool.Pool, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval) // puts a value into its channel, ticker.C, every interval
	defer ticker.Stop()
	for {
		// select waits until one of its cases can go ahead: stop, or the next tick.
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			releaseExpiredHolds(ctx, pool, logger)
		}
	}
}

// releaseExpiredHolds is one round: it releases expired holds one by one until none is left or ctx flips to "stop".
// A hold that fails is logged and skipped for the rest of the round, so it can't block the holds behind it; the next
// round tries it again.
func releaseExpiredHolds(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	var failed []string    // the IDs to skip
	for ctx.Err() == nil { // nil until ctx flips
		// Database calls are aborted when their ctx flips. WithoutCancel makes a copy that "stop" doesn't flip, so a
		// release in progress can finish; WithTimeout makes that copy flip by itself after releaseTimeout.
		holdCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
		id, err := releaseExpiredHold(holdCtx, pool, failed)
		cancel() // frees the timer; called directly, because defer would wait until the whole round is over
		if err != nil {
			logger.ErrorContext(ctx, "expired hold not released", "error", err)
			failed = append(failed, id)
		}
		if id == "" { // none left, or not even picking one worked (e.g. the database is down): the round is over
			return
		}
	}
}
