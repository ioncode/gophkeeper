package postgres_test

import (
	"context"
	"crypto/sha256"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/ioncode/gophkeeper/internal/server/repository/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func getTestPostgresDSN(ctx context.Context, t *testing.T) string {
	t.Helper()
	if dsn := os.Getenv("GK_DATABASE_DSN"); dsn != "" {
		return dsn
	}

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("gophkeeper_repo_test"),
		tcpostgres.WithUsername("gophkeeper"),
		tcpostgres.WithPassword("gophkeeper_secret"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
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

func TestPostgresRepositories(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	dsn := getTestPostgresDSN(ctx, t)
	require.NoError(t, postgres.RunMigrations(dsn))

	pool, err := postgres.NewPool(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()

	userRepo := postgres.NewUserRepo(pool)
	vaultRepo := postgres.NewVaultRepo(pool)

	login := "repo_user_" + uuid.NewString()
	salt := []byte("0123456789abcdef")

	created, err := userRepo.Create(ctx, domain.User{
		Login:    login,
		AuthHash: "bcrypt_hash_placeholder",
		KDFSalt:  salt,
	})
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, created.ID)

	// Дубликат логина
	_, err = userRepo.Create(ctx, domain.User{Login: login, AuthHash: "h", KDFSalt: salt})
	assert.ErrorIs(t, err, domain.ErrUserAlreadyExists)

	// Поиск существующего и несуществующего пользователя
	found, err := userRepo.GetByLogin(ctx, login)
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)

	_, err = userRepo.GetByLogin(ctx, "missing_"+uuid.NewString())
	assert.ErrorIs(t, err, domain.ErrInvalidCredentials)

	// Синхронизация и конфликт версий
	itemID := uuid.New()
	res1, err := vaultRepo.Sync(ctx, created.ID, 0, []domain.EncryptedItem{{
		ID:             itemID,
		Type:           domain.ItemTypeText,
		TitleEncrypted: []byte("title_v1"),
		Version:        0,
		Revision:       1,
	}})
	require.NoError(t, err)
	assert.Equal(t, int64(1), res1.CurrentServerVersion)
	assert.Empty(t, res1.Conflicts)

	// Попытка обновить со старой версией 0 -> конфликт
	res2, err := vaultRepo.Sync(ctx, created.ID, 0, []domain.EncryptedItem{{
		ID:             itemID,
		Type:           domain.ItemTypeText,
		TitleEncrypted: []byte("title_conflict"),
		Version:        0,
		Revision:       2,
	}})
	require.NoError(t, err)
	assert.Len(t, res2.Conflicts, 1)

	// Проверка владения и сохранения бинарного блоба
	owned, err := vaultRepo.VerifyOwnership(ctx, created.ID, itemID)
	require.NoError(t, err)
	assert.True(t, owned)

	blobData := []byte("encrypted_binary_content")
	sum := sha256.Sum256(blobData)
	require.NoError(t, vaultRepo.Save(ctx, domain.BlobInfo{
		ItemID:         itemID,
		ChecksumSHA256: sum[:],
		SizeBytes:      int64(len(blobData)),
	}, blobData))

	info, loaded, err := vaultRepo.Load(ctx, itemID)
	require.NoError(t, err)
	assert.Equal(t, blobData, loaded)
	assert.Equal(t, int64(len(blobData)), info.SizeBytes)

	_, _, err = vaultRepo.Load(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrItemNotFound)
}
