// Package relay moves events from the outbox table to the message broker.
package relay

import (
	"context"
	"hash/fnv"
	"log/slog"
	"sync"
	"time"

	"outbox-pattern/relay/internal/outbox"
)

const batchTimeout = 30 * time.Second

// Store claims pending events and marks the published ones.
type Store interface {
	ProcessBatch(ctx context.Context, limit int, handle outbox.HandleFunc) (int, error)
}

// Publisher sends one event to the broker and returns nil only once it is confirmed.
type Publisher interface {
	Publish(ctx context.Context, e outbox.Event) error
}

// Relay claims batches of pending events and publishes them in parallel.
type Relay struct {
	store        Store
	publishers   []Publisher // one per worker; each is used by a single goroutine at a time
	batchSize    int
	pollInterval time.Duration
	log          *slog.Logger
}

func New(store Store, publishers []Publisher, batchSize int, pollInterval time.Duration, log *slog.Logger) *Relay {
	return &Relay{
		store:        store,
		publishers:   publishers,
		batchSize:    batchSize,
		pollInterval: pollInterval,
		log:          log,
	}
}

// Run processes batches until ctx is cancelled. A batch that is already running
// is allowed to finish, so a shutdown does not leave published events unmarked.
func (r *Relay) Run(ctx context.Context) {
	r.log.Info("relay started", "workers", len(r.publishers), "batch_size", r.batchSize)
	for ctx.Err() == nil {
		claimed, published, err := r.runBatch(ctx)
		switch {
		case err != nil:
			r.log.Error("batch failed", "error", err)
		case claimed > 0:
			r.log.Info("batch done", "claimed", claimed, "published", published)
		}

		// Keep going without a pause only while the outbox is full of events we can publish.
		if err == nil && claimed == r.batchSize && published == claimed {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(r.pollInterval):
		}
	}
	r.log.Info("relay stopped")
}

func (r *Relay) runBatch(ctx context.Context) (claimed, published int, err error) {
	batchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), batchTimeout)
	defer cancel()

	claimed, err = r.store.ProcessBatch(batchCtx, r.batchSize, func(ctx context.Context, events []outbox.Event) []string {
		ids := r.publish(ctx, events)
		published = len(ids)
		return ids
	})
	return claimed, published, err
}

// publish spreads the events over the workers and returns the IDs that were confirmed.
//
// Events are assigned to a worker by user ID, so all events of one user go through the
// same worker, in order. Different users are published in parallel. When an event fails,
// the rest of that worker's lane is skipped: publishing a user's later event ahead of an
// earlier one would break the ordering. Skipped and failed events stay PENDING.
func (r *Relay) publish(ctx context.Context, events []outbox.Event) []string {
	lanes := make([][]outbox.Event, len(r.publishers))
	for _, e := range events {
		i := lane(e.UserID, len(lanes))
		lanes[i] = append(lanes[i], e)
	}

	results := make([][]string, len(lanes)) // each goroutine writes only its own slot
	var wg sync.WaitGroup
	for i, laneEvents := range lanes {
		if len(laneEvents) == 0 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, e := range laneEvents {
				if err := r.publishers[i].Publish(ctx, e); err != nil {
					r.log.Warn("publish failed, will retry", "event_id", e.ID, "type", e.Type, "error", err)
					return
				}
				results[i] = append(results[i], e.ID)
			}
		}()
	}
	wg.Wait()

	var ids []string
	for _, lanePublished := range results {
		ids = append(ids, lanePublished...)
	}
	return ids
}

// lane picks the worker for a user: the same user always maps to the same lane.
func lane(userID string, lanes int) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(userID))
	return int(h.Sum32() % uint32(lanes))
}
