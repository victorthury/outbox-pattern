package outbox

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reads and updates outbox_users.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// HandleFunc receives the claimed events and returns the IDs it managed to publish.
// Events it does not return stay PENDING and are claimed again on a later batch.
type HandleFunc func(ctx context.Context, events []Event) (publishedIDs []string)

// ProcessBatch claims up to limit pending events (oldest first) and hands them to handle.
// The rows stay locked (FOR UPDATE SKIP LOCKED) until the transaction ends, so several
// relay instances can run side by side without publishing the same event twice at once.
// The published IDs are marked PUBLISHED in the same transaction. It returns how many
// events were claimed.
func (s *Store) ProcessBatch(ctx context.Context, limit int, handle HandleFunc) (int, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // no-op after Commit

	rows, err := tx.Query(ctx, `
		SELECT id::text, event_type::text, user_id::text, payload, created_at
		FROM outbox_users
		WHERE status = 'PENDING'
		ORDER BY id
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, fmt.Errorf("claim events: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(&e.ID, &e.Type, &e.UserID, &e.Payload, &e.CreatedAt)
		return e, err
	})
	if err != nil {
		return 0, fmt.Errorf("read events: %w", err)
	}
	if len(events) == 0 {
		return 0, nil
	}

	// Publishing must finish even if the process is asked to stop mid-batch,
	// otherwise events published to the broker would not be marked as such.
	published := handle(ctx, events)

	if len(published) > 0 {
		_, err = tx.Exec(context.WithoutCancel(ctx), `
			UPDATE outbox_users
			SET status = 'PUBLISHED', published_at = now()
			WHERE id = ANY($1::uuid[])`, published)
		if err != nil {
			return len(events), fmt.Errorf("mark published: %w", err)
		}
	}
	if err := tx.Commit(context.WithoutCancel(ctx)); err != nil {
		return len(events), fmt.Errorf("commit: %w", err)
	}
	return len(events), nil
}
