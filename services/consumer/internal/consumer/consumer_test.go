package consumer

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"outbox-pattern/consumer/internal/idempotency"
)

// Needs RabbitMQ and Postgres: skipped unless RABBITMQ_URL and DATABASE_URL are set.
func TestRun_DuplicateMessageIsHandledOnce(t *testing.T) {
	rabbitURL, dbURL := os.Getenv("RABBITMQ_URL"), os.Getenv("DATABASE_URL")
	if rabbitURL == "" || dbURL == "" {
		t.Skip("RABBITMQ_URL and DATABASE_URL must be set")
	}

	// Arrange: a throwaway queue, a unique consumer name, a handler that counts calls
	suffix := time.Now().Format("150405.000000")
	queue, name := "test.consumer."+suffix, "test-consumer-"+suffix
	const messageID = "01a28cc8-5a93-772e-87a7-143a603552e9"

	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM processed_messages WHERE consumer = $1`, name)
		pool.Close()
	})

	var handled atomic.Int32
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	c, err := Dial(rabbitURL, queue, 10, name, idempotency.NewStore(pool),
		func(context.Context, Message) error { handled.Add(1); return nil }, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = c.ch.QueueDelete(queue, false, false, false)
		_ = c.Close()
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	// Act: the same message (same MessageId) is delivered 3 times
	pubCh, err := c.conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		err := pubCh.PublishWithContext(ctx, "", queue, false, false, amqp.Publishing{
			MessageId: messageID, Type: "NEW_USER_REGISTERED", Body: []byte(`{}`),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// Assert: wait until the queue is drained, then check the handler ran once
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		q, err := pubCh.QueueInspect(queue)
		if err != nil {
			t.Fatal(err)
		}
		if q.Messages == 0 {
			time.Sleep(200 * time.Millisecond) // let the last ack land
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := handled.Load(); got != 1 {
		t.Fatalf("handler ran %d times for 3 deliveries of the same message, want 1", got)
	}
}
