// Package consumer reads messages from a RabbitMQ queue and hands each one to a handler,
// once per message ID.
package consumer

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Message is what a handler receives.
type Message struct {
	ID          string // the idempotency key: the outbox event ID, set by the relay as MessageId
	Type        string
	RoutingKey  string
	UserID      string
	Redelivered bool
	Body        []byte
}

// Handler does the work for one message. Returning an error makes the message be retried.
type Handler func(ctx context.Context, m Message) error

// Deduper runs fn only the first time it sees (consumer, messageID) and reports whether it ran.
type Deduper interface {
	Once(ctx context.Context, consumer, messageID string, fn func(ctx context.Context) error) (bool, error)
}

const (
	handleTimeout = 10 * time.Second
	retryDelay    = time.Second // pause before putting a failed message back, to avoid a hot loop
)

// Consumer reads one queue.
type Consumer struct {
	conn     *amqp.Connection
	ch       *amqp.Channel
	queue    string
	prefetch int
	name     string // idempotency scope: keys are unique per (name, message ID)
	dedup    Deduper
	handle   Handler
	log      *slog.Logger
}

// Dial connects and declares the queue. The declaration matches the relay's
// (durable, no arguments) and is idempotent, so start order does not matter.
func Dial(url, queue string, prefetch int, name string, dedup Deduper, handle Handler, log *slog.Logger) (*Consumer, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connect to rabbitmq: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}
	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("declare queue: %w", err)
	}
	if err := ch.Qos(prefetch, 0, false); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("set prefetch: %w", err)
	}
	return &Consumer{conn: conn, ch: ch, queue: queue, prefetch: prefetch, name: name, dedup: dedup, handle: handle, log: log}, nil
}

// Closed is closed when the connection drops.
func (c *Consumer) Closed() <-chan *amqp.Error {
	return c.conn.NotifyClose(make(chan *amqp.Error, 1))
}

func (c *Consumer) Close() error { return c.conn.Close() }

// Run handles messages until ctx is cancelled. A message is acknowledged only after
// its handler finished and its idempotency key was committed, so a crash in between
// makes the broker deliver it again; the key then makes that copy a no-op.
func (c *Consumer) Run(ctx context.Context) error {
	const tag = "consumer"
	deliveries, err := c.ch.Consume(c.queue, tag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}
	c.log.Info("consumer started", "queue", c.queue, "consumer", c.name, "prefetch", c.prefetch)

	go func() {
		<-ctx.Done()
		// Stop new deliveries; the loop below ends once the ones in flight are handled.
		_ = c.ch.Cancel(tag, false)
	}()

	for d := range deliveries {
		if err := c.process(ctx, d); err != nil {
			return err
		}
	}
	c.log.Info("consumer stopped")
	return nil
}

func (c *Consumer) process(ctx context.Context, d amqp.Delivery) error {
	if d.MessageId == "" {
		// Without an ID there is no idempotency key: it cannot be handled safely.
		c.log.Error("message without message_id, discarding", "routing_key", d.RoutingKey)
		return d.Nack(false, false)
	}

	msg := Message{
		ID:          d.MessageId,
		Type:        d.Type,
		RoutingKey:  d.RoutingKey,
		Redelivered: d.Redelivered,
		Body:        d.Body,
	}
	if userID, ok := d.Headers["user_id"].(string); ok {
		msg.UserID = userID
	}

	// The work must finish even if a shutdown starts mid-message.
	hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), handleTimeout)
	defer cancel()

	ran, err := c.dedup.Once(hctx, c.name, msg.ID, func(ctx context.Context) error {
		return c.handle(ctx, msg)
	})
	switch {
	case err != nil:
		c.log.Error("message failed, will retry", "message_id", msg.ID, "error", err)
		time.Sleep(retryDelay)
		return d.Nack(false, true)
	case !ran:
		c.log.Info("duplicate message skipped", "message_id", msg.ID, "redelivered", msg.Redelivered)
	}
	return d.Ack(false)
}
