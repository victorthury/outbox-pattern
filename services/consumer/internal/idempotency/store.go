// Package idempotency makes message handling happen once per message ID.
package idempotency

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store keeps the idempotency keys in the processed_messages table
// (created by the users-api migrations).
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Once runs fn only if (consumer, messageID) was not handled before, and returns whether it ran.
//
// The key is inserted and fn runs inside one transaction:
//   - a repeated key hits the primary key, ON CONFLICT does nothing, and fn is skipped;
//   - if fn fails, the transaction rolls back, the key is not stored, and a retry runs fn again;
//   - two copies of the same message handled at the same time are serialized by the row lock:
//     the second waits for the first to commit, then sees the key and skips.
func (s *Store) Once(ctx context.Context, consumer, messageID string, fn func(ctx context.Context) error) (bool, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // no-op after Commit

	tag, err := tx.Exec(ctx, `
		INSERT INTO processed_messages (consumer, message_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, consumer, messageID)
	if err != nil {
		return false, fmt.Errorf("store idempotency key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil // already handled
	}

	if err := fn(ctx); err != nil {
		return false, fmt.Errorf("handle message: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}
