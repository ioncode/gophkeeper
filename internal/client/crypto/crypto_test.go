package crypto_test

import (
	"testing"
	"time"

	"github.com/ioncode/gophkeeper/internal/client/crypto"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeriveKeysAndEncryptDecrypt(t *testing.T) {
	salt, err := crypto.GenerateSalt()
	require.NoError(t, err)
	require.Len(t, salt, crypto.SaltSize)

	keys, err := crypto.DeriveKeys("MySuperMasterPass!2026", salt)
	require.NoError(t, err)
	require.Len(t, keys.AuthKey, crypto.KeySize)
	require.Len(t, keys.EncKey, crypto.KeySize)
	assert.NotEqual(t, keys.AuthKey, keys.EncKey)

	plaintext := []byte("sensitive secret payload")
	ciphertext, err := crypto.Encrypt(keys.EncKey, plaintext)
	require.NoError(t, err)
	assert.NotEqual(t, plaintext, ciphertext)

	decrypted, err := crypto.Decrypt(keys.EncKey, ciphertext)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)

	// Проверка ошибки при попытке расшифровки чужим ключом или повреждённым шифротекстом
	wrongKeys, err := crypto.DeriveKeys("WrongPassword", salt)
	require.NoError(t, err)
	_, err = crypto.Decrypt(wrongKeys.EncKey, ciphertext)
	assert.Error(t, err)

	_, err = crypto.Decrypt(keys.EncKey, []byte("short"))
	assert.Error(t, err)

	_, err = crypto.DeriveKeys("", salt)
	assert.Error(t, err)

	_, err = crypto.DeriveKeys("pass", []byte("short_salt"))
	assert.Error(t, err)
}

func TestTOTPAndParseURI(t *testing.T) {
	uri := "otpauth://totp/GitHub:ioncode?secret=JBSWY3DPEHPK3PXP&issuer=GitHub&algorithm=SHA256&digits=8&period=30"
	cfg, err := crypto.ParseOTPAuthURI(uri)
	require.NoError(t, err)
	assert.Equal(t, "GitHub", cfg.Issuer)
	assert.Equal(t, "ioncode", cfg.Account)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", cfg.Secret)
	assert.Equal(t, "SHA256", cfg.Algorithm)
	assert.Equal(t, 8, cfg.Digits)
	assert.Equal(t, 30, cfg.Period)

	fixedTime := time.Unix(1700000020, 0).UTC()
	res, err := crypto.GenerateTOTP(cfg, fixedTime)
	require.NoError(t, err)
	assert.Len(t, res.Code, 8)
	assert.Equal(t, 20, res.RemainingSeconds)

	// Проверка невалидных входных данных
	_, err = crypto.ParseOTPAuthURI("http://example.com")
	assert.Error(t, err)

	_, err = crypto.ParseOTPAuthURI("otpauth://totp/Test?issuer=Test")
	assert.Error(t, err)

	_, err = crypto.GenerateTOTP(domain.OTPPayload{Secret: ""}, fixedTime)
	assert.Error(t, err)
}
