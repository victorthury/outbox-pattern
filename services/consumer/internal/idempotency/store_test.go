package idempotency

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests need the real database (with the users-api migrations applied):
// they are skipped when DATABASE_URL is not set.
func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	consumer := "test-" + t.Name()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM processed_messages WHERE consumer = $1`, consumer)
		pool.Close()
	})
	return NewStore(pool), consumer
}

const msgID = "01a28cc8-5a93-772e-87a7-143a603552e9"

func TestOnce_RunsTheFirstTimeAndSkipsRepeats(t *testing.T) {
	// Arrange
	store, consumer := newTestStore(t)
	calls := 0
	fn := func(context.Context) error { calls++; return nil }

	// Act
	first, err1 := store.Once(context.Background(), consumer, msgID, fn)
	second, err2 := store.Once(context.Background(), consumer, msgID, fn)

	// Assert
	if err1 != nil || err2 != nil {
		t.Fatalf("unexpected errors: %v, %v", err1, err2)
	}
	if !first || second {
		t.Fatalf("ran = (%v, %v), want (true, false)", first, second)
	}
	if calls != 1 {
		t.Fatalf("fn ran %d times, want 1", calls)
	}
}

func TestOnce_FailedHandlerCanBeRetried(t *testing.T) {
	// Arrange
	store, consumer := newTestStore(t)
	calls := 0

	// Act: the first attempt fails, the retry succeeds
	_, errFirst := store.Once(context.Background(), consumer, msgID, func(context.Context) error {
		calls++
		return errors.New("boom")
	})
	ran, errRetry := store.Once(context.Background(), consumer, msgID, func(context.Context) error {
		calls++
		return nil
	})

	// Assert: the failure did not burn the key
	if errFirst == nil {
		t.Fatal("expected the first attempt to fail")
	}
	if errRetry != nil || !ran || calls != 2 {
		t.Fatalf("retry: ran=%v err=%v calls=%d, want ran=true err=nil calls=2", ran, errRetry, calls)
	}
}

func TestOnce_SameMessageInParallelRunsOnce(t *testing.T) {
	// Arrange
	store, consumer := newTestStore(t)
	var calls atomic.Int32
	var wg sync.WaitGroup

	// Act: 8 copies of the same message handled at the same time
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = store.Once(context.Background(), consumer, msgID, func(context.Context) error {
				calls.Add(1)
				return nil
			})
		}()
	}
	wg.Wait()

	// Assert
	if calls.Load() != 1 {
		t.Fatalf("fn ran %d times, want 1", calls.Load())
	}
}

func TestOnce_DifferentConsumersDoNotShareKeys(t *testing.T) {
	// Arrange
	store, consumer := newTestStore(t)
	other := consumer + "-other"
	t.Cleanup(func() {
		_, _ = store.pool.Exec(context.Background(), `DELETE FROM processed_messages WHERE consumer = $1`, other)
	})
	fn := func(context.Context) error { return nil }

	// Act
	a, _ := store.Once(context.Background(), consumer, msgID, fn)
	b, _ := store.Once(context.Background(), other, msgID, fn)

	// Assert
	if !a || !b {
		t.Fatalf("ran = (%v, %v), want both true", a, b)
	}
}
