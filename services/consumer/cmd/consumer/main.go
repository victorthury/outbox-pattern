// Command consumer reads the users.events queue and prints each message, once per message ID.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"outbox-pattern/consumer/internal/config"
	"outbox-pattern/consumer/internal/consumer"
	"outbox-pattern/consumer/internal/idempotency"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("consumer exited", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()
	pingCtx, cancelPing := context.WithTimeout(ctx, 10*time.Second)
	defer cancelPing()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}

	// The only work this consumer does for now: print the message.
	printMessage := func(_ context.Context, m consumer.Message) error {
		log.Info("message received",
			"message_id", m.ID,
			"type", m.Type,
			"routing_key", m.RoutingKey,
			"user_id", m.UserID,
			"redelivered", m.Redelivered,
			"payload", string(m.Body),
		)
		return nil
	}

	c, err := consumer.Dial(cfg.RabbitMQURL, cfg.Queue, cfg.Prefetch, cfg.Name,
		idempotency.NewStore(pool), printMessage, log)
	if err != nil {
		return err
	}
	defer c.Close()

	// If the connection drops, exit non-zero so the container restarts and reconnects.
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		select {
		case amqpErr := <-c.Closed():
			if amqpErr != nil {
				cancel(fmt.Errorf("rabbitmq connection lost: %w", amqpErr))
			}
		case <-runCtx.Done():
		}
	}()

	if err := c.Run(runCtx); err != nil {
		return err
	}
	if cause := context.Cause(runCtx); cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}
	return nil
}
