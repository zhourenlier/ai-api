//go:build integration

package integration

import (
	"os"
	"testing"
)

func TestIntegrationEnvironmentIsExplicitlyEnabled(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 and provide external PostgreSQL and RabbitMQ addresses")
	}
	for _, name := range []string{"DATABASE_DSN", "RABBITMQ_URL", "ADMIN_BASE_URL", "ADMIN_USERNAME", "ADMIN_PASSWORD"} {
		if os.Getenv(name) == "" {
			t.Fatalf("%s is required for integration tests", name)
		}
	}
}
