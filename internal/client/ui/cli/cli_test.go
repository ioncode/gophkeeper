package cli_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/client/ui/cli"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCLICommandsOffline(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "cli_vault.db")
	pass := "CLIMasterPass!2026"

	store, err := storage.Open(dbPath)
	require.NoError(t, err)

	salt, err := crypto.GenerateSalt()
	require.NoError(t, err)
	require.NoError(t, store.SaveSession(storage.Session{
		Login:     "cli_user",
		KDFSalt:   salt,
		UpdatedAt: time.Now(),
	}))

	mgr := syncclient.NewVaultManager(store, nil)
	require.NoError(t, mgr.Unlock(pass))

	_, err = mgr.SaveStructured(uuid.Nil, domain.ItemTypeOTP, "GitHub2FA", domain.OTPPayload{
		Issuer:    "GitHub",
		Secret:    "JBSWY3DPEHPK3PXP",
		Algorithm: "SHA1",
		Digits:    crypto.DefaultOTPDigits,
		Period:    crypto.DefaultOTPPeriod,
	}, "2fa")
	require.NoError(t, err)

	binID, err := mgr.SaveBinary(uuid.Nil, "SecretDoc", []byte("hello binary world"), "doc")
	require.NoError(t, err)
	require.NoError(t, store.Close())

	// 1. Проверка команды version
	cmd := cli.NewRootCmd(cli.BuildInfo{Version: "1.0.0", Date: "2026-12-29", Commit: "abc1234"})
	cmd.SetArgs([]string{"version"})
	require.NoError(t, cmd.Execute())

	// 2. Проверка команды list
	cmd = cli.NewRootCmd(cli.BuildInfo{})
	cmd.SetArgs([]string{"--db", dbPath, "list", "-p", pass})
	require.NoError(t, cmd.Execute())

	// 3. Проверка команды otp
	cmd = cli.NewRootCmd(cli.BuildInfo{})
	cmd.SetArgs([]string{"--db", dbPath, "otp", "-t", "GitHub2FA", "-p", pass})
	require.NoError(t, cmd.Execute())

	// 4. Проверка команды get-file из локального кэша
	outFile := filepath.Join(tmpDir, "restored.txt")
	cmd = cli.NewRootCmd(cli.BuildInfo{})
	cmd.SetArgs([]string{"--db", dbPath, "get-file", "--id", binID.String(), "-o", outFile, "-p", pass})
	require.NoError(t, cmd.Execute())

	restored, err := os.ReadFile(outFile)
	require.NoError(t, err)
	require.Equal(t, "hello binary world", string(restored))
}
