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
