package config_test

import (
	"testing"

	"github.com/ioncode/gophkeeper/internal/client/config"
	"github.com/stretchr/testify/assert"
)

func TestClientConfigLoadFromEnv(t *testing.T) {
	t.Setenv("GK_SERVER_ADDR", "")
	t.Setenv("GK_DB_PATH", "")
	t.Setenv("GK_ENABLE_TLS", "")
	t.Setenv("GK_SKIP_TLS_VERIFY", "")
	t.Setenv("GK_CA_CERT", "")

	// Проверка безопасных значений по умолчанию (Secure by Default)
	defCfg := config.LoadFromEnv()
	assert.True(t, defCfg.EnableTLS)
	assert.False(t, defCfg.SkipTLSVerify)
	assert.Empty(t, defCfg.TLSCACert)

	// Проверка переопределения через переменные окружения
	t.Setenv("GK_SERVER_ADDR", "10.0.0.5:3200")
	t.Setenv("GK_DB_PATH", "/tmp/custom_vault.db")
	t.Setenv("GK_ENABLE_TLS", "false")
	t.Setenv("GK_SKIP_TLS_VERIFY", "true")
	t.Setenv("GK_CA_CERT", "/etc/ssl/certs/gk-ca.pem")

	cfg := config.LoadFromEnv()
	assert.Equal(t, "10.0.0.5:3200", cfg.ServerAddr)
	assert.Equal(t, "/tmp/custom_vault.db", cfg.DBPath)
	assert.False(t, cfg.EnableTLS)
	assert.True(t, cfg.SkipTLSVerify)
	assert.Equal(t, "/etc/ssl/certs/gk-ca.pem", cfg.TLSCACert)
}
