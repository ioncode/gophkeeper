package config_test

import (
	"testing"

	"github.com/ioncode/gophkeeper/internal/server/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerConfigLoadAndValidate(t *testing.T) {
	cfg, err := config.Load([]string{
		"-d", "postgres://user:pass@localhost:5432/db",
		"--jwt-secret", "secret123",
		"--max-blob-mb", "10",
		"-s=false",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(10*1024*1024), cfg.MaxBlobBytes())
	assert.NoError(t, cfg.Validate())

	cfg.MaxBlobSizeMB = 0
	assert.Error(t, cfg.Validate())

	cfg.MaxBlobSizeMB = 10
	cfg.TLSCertPath = "only_cert.pem"
	assert.Error(t, cfg.Validate())
}

func TestServerConfigLoadAndAutoValidate(t *testing.T) {
	cfg, err := config.Load([]string{
		"-d", "postgres://user:pass@localhost:5432/db",
		"--jwt-secret", "secret123",
		"--max-blob-mb", "10",
		"-s=false",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(10*1024*1024), cfg.MaxBlobBytes())

	// confy автоматически вызывает ServerConfig.Validate() внутри Load()
	_, err = config.Load([]string{
		"-d", "postgres://user:pass@localhost:5432/db",
		"--jwt-secret", "secret123",
		"--max-blob-mb", "0",
	})
	assert.Error(t, err)

	_, err = config.Load([]string{
		"-d", "postgres://user:pass@localhost:5432/db",
		"--jwt-secret", "secret123",
		"--tls-cert", "only_cert.pem",
	})
	assert.Error(t, err)
}
