package relay

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"outbox-pattern/relay/internal/outbox"
)

// fakePublisher records what it published and can fail or block on demand.
type fakePublisher struct {
	mu      sync.Mutex
	got     []outbox.Event
	failIDs map[string]bool
	onCall  func()
}

func (f *fakePublisher) Publish(_ context.Context, e outbox.Event) error {
	if f.onCall != nil {
		f.onCall()
	}
	if f.failIDs[e.ID] {
		return errors.New("boom")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, e)
	return nil
}

func newRelay(publishers ...Publisher) *Relay {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(nil, publishers, 100, time.Millisecond, log)
}

func TestPublish_ReturnsEveryPublishedID(t *testing.T) {
	// Arrange
	r := newRelay(&fakePublisher{}, &fakePublisher{}, &fakePublisher{})
	var events []outbox.Event
	for i := range 20 {
		events = append(events, outbox.Event{ID: "e" + strconv.Itoa(i), UserID: "u" + strconv.Itoa(i)})
	}

	// Act
	ids := r.publish(context.Background(), events)

	// Assert
	if len(ids) != len(events) {
		t.Fatalf("published %d events, want %d", len(ids), len(events))
	}
}

func TestPublish_RunsWorkersInParallel(t *testing.T) {
	// Arrange: every publisher waits for all the others, so this only finishes if they run concurrently.
	const workers = 4
	var barrier sync.WaitGroup
	barrier.Add(workers)
	publishers := make([]Publisher, workers)
	for i := range publishers {
		publishers[i] = &fakePublisher{onCall: func() { barrier.Done(); barrier.Wait() }}
	}
	r := newRelay(publishers...)

	// one event per lane: find users that land on each lane
	events := make([]outbox.Event, 0, workers)
	seen := map[int]bool{}
	for i := 0; len(events) < workers; i++ {
		user := "user-" + strconv.Itoa(i)
		if l := lane(user, workers); !seen[l] {
			seen[l] = true
			events = append(events, outbox.Event{ID: user, UserID: user})
		}
	}

	// Act
	done := make(chan []string, 1)
	go func() { done <- r.publish(context.Background(), events) }()

	// Assert
	select {
	case ids := <-done:
		if len(ids) != workers {
			t.Fatalf("published %d, want %d", len(ids), workers)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("workers did not run in parallel (deadlock on the barrier)")
	}
}

func TestPublish_KeepsOrderPerUser(t *testing.T) {
	// Arrange
	pubs := []*fakePublisher{{}, {}, {}}
	r := newRelay(pubs[0], pubs[1], pubs[2])
	var events []outbox.Event
	for n := range 5 {
		for _, user := range []string{"alice", "bob", "carol"} {
			events = append(events, outbox.Event{ID: user + "-" + strconv.Itoa(n), UserID: user})
		}
	}

	// Act
	r.publish(context.Background(), events)

	// Assert: per user, events were published in the order they were claimed
	for _, user := range []string{"alice", "bob", "carol"} {
		var order []string
		for _, p := range pubs {
			for _, e := range p.got {
				if e.UserID == user {
					order = append(order, e.ID)
				}
			}
		}
		want := []string{user + "-0", user + "-1", user + "-2", user + "-3", user + "-4"}
		if !slices.Equal(order, want) {
			t.Errorf("%s: published %v, want %v", user, order, want)
		}
	}
}

func TestPublish_FailureSkipsLaterEventsOfThatLaneOnly(t *testing.T) {
	// Arrange: one worker, so everything shares one lane
	p := &fakePublisher{failIDs: map[string]bool{"e2": true}}
	r := newRelay(p)
	events := []outbox.Event{
		{ID: "e1", UserID: "u"}, {ID: "e2", UserID: "u"}, {ID: "e3", UserID: "u"},
	}

	// Act
	ids := r.publish(context.Background(), events)

	// Assert: e2 failed, e3 must not jump ahead of it, e1 is still confirmed
	if !slices.Equal(ids, []string{"e1"}) {
		t.Fatalf("published %v, want [e1]", ids)
	}
}

func TestLane_IsStableAndInRange(t *testing.T) {
	// Arrange
	user := "0192b2c4-7d3e-7000-8000-000000000001"

	// Act
	first := lane(user, 4)
	second := lane(user, 4)

	// Assert
	if first != second {
		t.Fatalf("lane changed between calls: %d vs %d", first, second)
	}
	if first < 0 || first >= 4 {
		t.Fatalf("lane %d out of range", first)
	}
}
