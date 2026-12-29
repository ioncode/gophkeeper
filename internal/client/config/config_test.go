package config_test

import (
	"testing"

	"github.com/ioncode/gophkeeper/internal/client/config"
	"github.com/stretchr/testify/assert"
)

func TestClientConfigLoadFromEnv(t *testing.T) {
	t.Setenv("GK_SERVER_ADDR", "10.0.0.5:3200")
	t.Setenv("GK_DB_PATH", "/tmp/custom_vault.db")
	t.Setenv("GK_ENABLE_TLS", "true")
	t.Setenv("GK_SKIP_TLS_VERIFY", "false")

	cfg := config.LoadFromEnv()
	assert.Equal(t, "10.0.0.5:3200", cfg.ServerAddr)
	assert.Equal(t, "/tmp/custom_vault.db", cfg.DBPath)
	assert.True(t, cfg.EnableTLS)
	assert.False(t, cfg.SkipTLSVerify)
}
