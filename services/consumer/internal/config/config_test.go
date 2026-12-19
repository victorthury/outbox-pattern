package config

import "testing"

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
	if cfg.Queue != "users.events" || cfg.Prefetch != 10 || cfg.Name != "users-events-printer" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoad_RequiresURL(t *testing.T) {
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

func TestLoad_RejectsInvalidPrefetch(t *testing.T) {
	// Arrange
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("RABBITMQ_URL", "amqp://x")
	t.Setenv("CONSUMER_PREFETCH", "0")

	// Act
	_, err := Load()

	// Assert
	if err == nil {
		t.Fatal("expected an error for CONSUMER_PREFETCH=0")
	}
}
