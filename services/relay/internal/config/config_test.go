package config

import (
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	// Arrange
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("RABBITMQ_URL", "amqp://x")

	// Act
	cfg, err := Load()

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workers != 4 || cfg.BatchSize != 100 || cfg.PollInterval != time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoad_RequiresURLs(t *testing.T) {
	// Arrange
	t.Setenv("DATABASE_URL", "")
	t.Setenv("RABBITMQ_URL", "")

	// Act
	_, err := Load()

	// Assert
	if err == nil {
		t.Fatal("expected an error for the missing URLs")
	}
}

func TestLoad_RejectsInvalidNumbers(t *testing.T) {
	// Arrange
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("RABBITMQ_URL", "amqp://x")
	t.Setenv("RELAY_WORKERS", "0")

	// Act
	_, err := Load()

	// Assert
	if err == nil {
		t.Fatal("expected an error for RELAY_WORKERS=0")
	}
}
