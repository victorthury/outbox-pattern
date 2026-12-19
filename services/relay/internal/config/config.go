// Package config loads the relay settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL  string
	RabbitMQURL  string
	Exchange     string
	Queue        string
	Workers      int           // parallel publishers
	BatchSize    int           // events claimed per batch
	PollInterval time.Duration // wait when the outbox is empty
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		RabbitMQURL: os.Getenv("RABBITMQ_URL"),
		Exchange:    getenv("RABBITMQ_EXCHANGE", "users.events"),
		Queue:       getenv("RABBITMQ_QUEUE", "users.events"),
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.RabbitMQURL == "" {
		errs = append(errs, errors.New("RABBITMQ_URL is required"))
	}

	var err error
	if cfg.Workers, err = getInt("RELAY_WORKERS", 4); err != nil {
		errs = append(errs, err)
	}
	if cfg.BatchSize, err = getInt("RELAY_BATCH_SIZE", 100); err != nil {
		errs = append(errs, err)
	}
	if cfg.PollInterval, err = getDuration("RELAY_POLL_INTERVAL", time.Second); err != nil {
		errs = append(errs, err)
	}
	return cfg, errors.Join(errs...)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, v)
	}
	return n, nil
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration like 500ms or 2s, got %q", key, v)
	}
	return d, nil
}
