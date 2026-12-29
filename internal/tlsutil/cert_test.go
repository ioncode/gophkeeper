package tlsutil_test

import (
	"crypto/tls"
	"testing"

	"github.com/ioncode/gophkeeper/internal/tlsutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadOrGenerateConfig(t *testing.T) {
	cfg, err := tlsutil.LoadOrGenerateConfig("", "", "127.0.0.1:3200", "example.local:8080")
	require.NoError(t, err)
	require.Len(t, cfg.Certificates, 1)
	assert.Equal(t, uint16(tls.VersionTLS13), cfg.MinVersion)

	_, err = tlsutil.LoadOrGenerateConfig("nonexistent_cert.pem", "nonexistent_key.pem")
	assert.Error(t, err)
}
