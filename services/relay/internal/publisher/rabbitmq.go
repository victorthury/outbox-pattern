// Package publisher publishes outbox events to RabbitMQ.
package publisher

import (
	"context"
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"outbox-pattern/relay/internal/outbox"
)

// routingKeys maps an outbox event type to its RabbitMQ routing key.
var routingKeys = map[string]string{
	"NEW_USER_REGISTERED": "user.registered",
	"USER_UPDATED":        "user.updated",
}

// RoutingKey returns the routing key of an event type.
func RoutingKey(eventType string) (string, error) {
	key, ok := routingKeys[eventType]
	if !ok {
		return "", fmt.Errorf("unknown event type %q", eventType)
	}
	return key, nil
}

// Connection is one AMQP connection shared by all publishers.
type Connection struct {
	conn     *amqp.Connection
	exchange string
}

// Dial connects and declares the topology: a durable topic exchange and a durable queue
// bound to user.*, so events are not dropped before a consumer declares its own queue.
func Dial(url, exchange, queue string) (*Connection, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connect to rabbitmq: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open channel: %w", err)
	}
	defer ch.Close()

	if err := ch.ExchangeDeclare(exchange, "topic", true, false, false, false, nil); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("declare exchange: %w", err)
	}
	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("declare queue: %w", err)
	}
	if err := ch.QueueBind(queue, "user.*", exchange, false, nil); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("bind queue: %w", err)
	}
	return &Connection{conn: conn, exchange: exchange}, nil
}

// Closed is closed when the connection drops, so the caller can stop and restart.
func (c *Connection) Closed() <-chan *amqp.Error {
	return c.conn.NotifyClose(make(chan *amqp.Error, 1))
}

func (c *Connection) Close() error { return c.conn.Close() }

// NewPublisher opens a dedicated channel. A channel is not safe for concurrent
// publishing with confirms, so each worker gets its own Publisher.
func (c *Connection) NewPublisher() (*Publisher, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open channel: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}
	return &Publisher{
		ch:       ch,
		exchange: c.exchange,
		returns:  ch.NotifyReturn(make(chan amqp.Return, 1)),
	}, nil
}

// Publisher publishes events on one channel. It is not safe for concurrent use.
type Publisher struct {
	ch       *amqp.Channel
	exchange string
	returns  chan amqp.Return
}

// Publish sends the event and waits for the broker to confirm it, so a nil error means
// the message was accepted and routed to at least one queue (at-least-once delivery:
// consumers must deduplicate by MessageId, which is the outbox event ID).
func (p *Publisher) Publish(ctx context.Context, e outbox.Event) error {
	key, err := RoutingKey(e.Type)
	if err != nil {
		return err
	}

	confirmation, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, p.exchange, key,
		true, // mandatory: the broker returns the message if no queue matches
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			MessageId:    e.ID,
			Type:         e.Type,
			Timestamp:    e.CreatedAt,
			Headers:      amqp.Table{"user_id": e.UserID},
			Body:         e.Payload,
		})
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	acked, err := confirmation.WaitContext(waitCtx)
	if err != nil {
		return fmt.Errorf("wait for confirm: %w", err)
	}
	if !acked {
		return errors.New("broker nacked the message")
	}

	// basic.return is delivered before basic.ack for the same message.
	select {
	case r := <-p.returns:
		return fmt.Errorf("unroutable message (%d %s)", r.ReplyCode, r.ReplyText)
	default:
		return nil
	}
}

func (p *Publisher) Close() error { return p.ch.Close() }
