// Package config loads the consumer settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL string
	RabbitMQURL string
	Queue       string
	Name        string // idempotency scope of this consumer
	Prefetch    int    // unacknowledged messages the broker may send at once
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		RabbitMQURL: os.Getenv("RABBITMQ_URL"),
		Name:        getenv("CONSUMER_NAME", "users-events-printer"),
		Queue:       getenv("RABBITMQ_QUEUE", "users.events"),
		Prefetch:    10,
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.RabbitMQURL == "" {
		errs = append(errs, errors.New("RABBITMQ_URL is required"))
	}
	if v := os.Getenv("CONSUMER_PREFETCH"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("CONSUMER_PREFETCH must be a positive integer, got %q", v))
		} else {
			cfg.Prefetch = n
		}
	}
	return cfg, errors.Join(errs...)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
