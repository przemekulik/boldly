// The Service type, which answers the BookingService calls defined in proto/boldly/booking/v1/booking.proto.

package booking

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/rpcerr"
	"github.com/przemekulik/boldly/gen/go/boldly/booking/v1/bookingv1connect"
)

// Service answers BookingService calls from the database.
type Service struct {
	pool *pgxpool.Pool // the database connections; every change here is a transaction (pool.Begin)
	errs rpcerr.Errors // turns errors into answers and writes their log lines (Hide, Reject)
}

// NewService returns a Service that works on the database through pool and writes its log lines to logger.
func NewService(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	return &Service{pool: pool, errs: rpcerr.New(logger)}
}

// Compile-time check that Service has every method the generated Connect code calls.
var _ bookingv1connect.BookingServiceHandler = (*Service)(nil)
