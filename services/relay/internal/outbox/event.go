// Package outbox holds the outbox event model and its PostgreSQL store.
package outbox

import "time"

// Event is one row of the outbox_users table.
type Event struct {
	ID        string
	Type      string // NEW_USER_REGISTERED, USER_UPDATED
	UserID    string
	Payload   []byte // raw JSON, forwarded as-is
	CreatedAt time.Time
}
