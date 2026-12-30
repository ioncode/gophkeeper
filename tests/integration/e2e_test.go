package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/domain"
	grpcserver "github.com/ioncode/gophkeeper/internal/server/delivery/grpc"
	"github.com/ioncode/gophkeeper/internal/server/repository/postgres"
	"github.com/ioncode/gophkeeper/internal/server/usecase"
	"github.com/ioncode/ulog/v3/adapters/uzerolog"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	testJWTSecret    = "integration_test_jwt_secret_key"
	testTokenTTL     = time.Hour
	testMaxBlobBytes = 25 * 1024 * 1024
	testBinarySize   = 1024 * 1024
	pgStartupTimeout = 30 * time.Second
	pgLogOccurrences = 2
)

func setupTestPostgresDSN(ctx context.Context, t *testing.T) string {
	t.Helper()

	if dsn := os.Getenv("GK_DATABASE_DSN"); dsn != "" {
		return dsn
	}

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("gophkeeper_test"),
		tcpostgres.WithUsername("gophkeeper"),
		tcpostgres.WithPassword("gophkeeper_secret"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(pgLogOccurrences).
				WithStartupTimeout(pgStartupTimeout),
		),
	)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = testcontainers.TerminateContainer(pgContainer)
	})

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	return connStr
}

func TestFullClientServerSyncE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	dsn := setupTestPostgresDSN(ctx, t)

	require.NoError(t, postgres.RunMigrations(dsn))
	pool, err := postgres.NewPool(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()

	userRepo := postgres.NewUserRepo(pool)
	vaultRepo := postgres.NewVaultRepo(pool)
	authUC := usecase.NewAuthService(userRepo, testJWTSecret, testTokenTTL)
	vaultUC := usecase.NewVaultService(vaultRepo, vaultRepo, testMaxBlobBytes)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = lis.Close() }()

	nativeLog := zerolog.New(os.Stdout).With().Timestamp().Logger()
	log := uzerolog.NewZerologAdapter(nativeLog)
	srv := grpcserver.NewServer(authUC, vaultUC, authUC, testMaxBlobBytes, nil, log)
	go func() {
		_ = srv.Serve(lis)
	}()
	defer srv.Stop()

	tmpDir := t.TempDir()
	storeA, err := storage.Open(filepath.Join(tmpDir, "client_a.db"))
	require.NoError(t, err)
	defer func() { _ = storeA.Close() }()

	storeB, err := storage.Open(filepath.Join(tmpDir, "client_b.db"))
	require.NoError(t, err)
	defer func() { _ = storeB.Close() }()

	grpcA, err := syncclient.NewGRPCClient(lis.Addr().String(), false, true, "")
	require.NoError(t, err)
	defer func() { _ = grpcA.Close() }()

	grpcB, err := syncclient.NewGRPCClient(lis.Addr().String(), false, true, "")
	require.NoError(t, err)
	defer func() { _ = grpcB.Close() }()

	mgrA := syncclient.NewVaultManager(storeA, grpcA)
	mgrB := syncclient.NewVaultManager(storeB, grpcB)

	login := "e2e_user_" + uuid.NewString()
	masterPass := "StrongMasterPassword!2026"

	// 1. Клиент А регистрируется и добавляет все 5 типов секретов
	require.NoError(t, mgrA.Register(ctx, login, masterPass))

	credID, err := mgrA.SaveStructured(uuid.Nil, domain.ItemTypeCredential, "GitHub", domain.CredentialPayload{
		Login:    "ioncode",
		Password: "gh_secret_password",
		URL:      "https://github.com",
	}, "work account")
	require.NoError(t, err)

	_, err = mgrA.SaveStructured(uuid.Nil, domain.ItemTypeText, "Recovery Codes", domain.TextPayload{
		Content: "1111-2222-3333",
	}, "backup")
	require.NoError(t, err)

	_, err = mgrA.SaveStructured(uuid.Nil, domain.ItemTypeCard, "Main Card", domain.CardPayload{
		Number:     "4276 0000 1111 2222",
		HolderName: "IVAN PETROV",
		Expiry:     "09/29",
		CVV:        "999",
	}, "personal")
	require.NoError(t, err)

	_, err = mgrA.SaveStructured(uuid.Nil, domain.ItemTypeOTP, "AWS MFA", domain.OTPPayload{
		Issuer:    "AWS",
		Account:   "admin",
		Secret:    "JBSWY3DPEHPK3PXP",
		Algorithm: "SHA1",
		Digits:    crypto.DefaultOTPDigits,
		Period:    crypto.DefaultOTPPeriod,
	}, "2fa")
	require.NoError(t, err)

	rawBin := make([]byte, testBinarySize)
	_, err = rand.Read(rawBin)
	require.NoError(t, err)

	binID, err := mgrA.SaveBinary(uuid.Nil, "SSH Private Key", rawBin, "ed25519")
	require.NoError(t, err)

	conflicts, err := mgrA.Sync(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, conflicts)

	// 2. Клиент Б входит под тем же пользователем, синхронизируется и проверяет все 5 типов данных
	require.NoError(t, mgrB.Login(ctx, login, masterPass))
	conflictsB, err := mgrB.Sync(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, conflictsB)

	itemsB, err := mgrB.ListDecrypted()
	require.NoError(t, err)
	require.Len(t, itemsB, 5)

	downloadedBin, err := mgrB.GetDecryptedBinary(ctx, binID)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(rawBin, downloadedBin))

	// 3. Проверка конфликта версий
	_, err = mgrA.SaveStructured(credID, domain.ItemTypeCredential, "GitHub Updated", domain.CredentialPayload{
		Login:    "ioncode",
		Password: "new_password_from_A",
	}, "updated")
	require.NoError(t, err)
	_, err = mgrA.Sync(ctx)
	require.NoError(t, err)

	_, err = mgrB.SaveStructured(credID, domain.ItemTypeCredential, "GitHub Offline B", domain.CredentialPayload{
		Login:    "ioncode",
		Password: "offline_password_from_B",
	}, "conflict")
	require.NoError(t, err)

	conflictsB, err = mgrB.Sync(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, conflictsB)

	itemsAfterConflict, err := mgrB.ListDecrypted()
	require.NoError(t, err)
	for _, it := range itemsAfterConflict {
		if it.ID == credID {
			var p domain.CredentialPayload
			require.NoError(t, json.Unmarshal(it.Payload, &p))
			assert.Equal(t, "new_password_from_A", p.Password)
			assert.Equal(t, int32(2), it.Revision)
		}
	}

	// 4. Проверка удаления записи
	require.NoError(t, mgrA.Delete(binID))
	_, err = mgrA.Sync(ctx)
	require.NoError(t, err)

	_, err = mgrB.Sync(ctx)
	require.NoError(t, err)
	finalItemsB, err := mgrB.ListDecrypted()
	require.NoError(t, err)
	assert.Len(t, finalItemsB, 4)
}
