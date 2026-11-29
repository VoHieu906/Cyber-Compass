package system

import "context"

// Database is what the health check needs from the database: an answer to a ping. *sql.DB has it.
type Database interface {
	PingContext(ctx context.Context) error
}
