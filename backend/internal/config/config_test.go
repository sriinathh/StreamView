package config

import (
	"os"
	"testing"
)

func TestConfigDefaultPort(t *testing.T) {
	os.Unsetenv("PORT")
	os.Unsetenv("SERVER_PORT")

	cfg := Load()
	if cfg.Server.Port != 8080 {
		t.Errorf("expected default port 8080, got %d", cfg.Server.Port)
	}
}

func TestConfigCustomPort(t *testing.T) {
	t.Setenv("PORT", "9090")

	cfg := Load()
	if cfg.Server.Port != 9090 {
		t.Errorf("expected custom port 9090, got %d", cfg.Server.Port)
	}
}

func TestConfigModes(t *testing.T) {
	t.Setenv("STREAMVIEW_MODE", "worker")
	t.Setenv("WORKER_ID", "worker-node-42")

	cfg := Load()
	if cfg.Mode != "worker" {
		t.Errorf("expected mode 'worker', got '%s'", cfg.Mode)
	}
	if cfg.Worker.ID != "worker-node-42" {
		t.Errorf("expected worker id 'worker-node-42', got '%s'", cfg.Worker.ID)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("expected valid config, got error: %v", err)
	}
}

func TestConfigValidateErrors(t *testing.T) {
	t.Setenv("STREAMVIEW_MODE", "invalid_mode")
	cfg := Load()
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected validation error for invalid mode, got nil")
	}
}

func TestSaaSRequiresPersistentDatabaseCredentials(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("SAAS_ENABLED", "true")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DB_PASSWORD", "")

	if err := Load().Validate(); err == nil {
		t.Fatal("expected SaaS configuration without database credentials to fail")
	}
}
