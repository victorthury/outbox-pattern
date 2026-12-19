// Command relay publishes the events of the outbox table to RabbitMQ.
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

	"outbox-pattern/relay/internal/config"
	"outbox-pattern/relay/internal/outbox"
	"outbox-pattern/relay/internal/publisher"
	"outbox-pattern/relay/internal/relay"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("relay exited", "error", err)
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

	conn, err := publisher.Dial(cfg.RabbitMQURL, cfg.Exchange, cfg.Queue)
	if err != nil {
		return err
	}
	defer conn.Close()

	publishers := make([]relay.Publisher, cfg.Workers)
	for i := range publishers {
		p, err := conn.NewPublisher()
		if err != nil {
			return err
		}
		defer p.Close()
		publishers[i] = p
	}

	// If the broker connection drops, stop and exit non-zero: the container
	// restarts (restart: unless-stopped) and reconnects from scratch.
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		select {
		case amqpErr := <-conn.Closed():
			if amqpErr != nil {
				cancel(fmt.Errorf("rabbitmq connection lost: %w", amqpErr))
			}
		case <-runCtx.Done():
		}
	}()

	r := relay.New(outbox.NewStore(pool), publishers, cfg.BatchSize, cfg.PollInterval, log)
	r.Run(runCtx)

	if cause := context.Cause(runCtx); cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}
	return nil
}
