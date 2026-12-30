package usecase_test

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/ioncode/gophkeeper/internal/server/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memUserRepo struct {
	users map[string]domain.User
}

func (m *memUserRepo) Create(_ context.Context, u domain.User) (domain.User, error) {
	if _, ok := m.users[u.Login]; ok {
		return domain.User{}, domain.ErrUserAlreadyExists
	}
	u.ID = uuid.New()
	u.CreatedAt = time.Now()
	m.users[u.Login] = u
	return u, nil
}

func (m *memUserRepo) GetByLogin(_ context.Context, login string) (domain.User, error) {
	u, ok := m.users[login]
	if !ok {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

type memVaultRepo struct {
	owned bool
	blobs map[uuid.UUID][]byte
	infos map[uuid.UUID]domain.BlobInfo
}

func (m *memVaultRepo) Sync(_ context.Context, _ uuid.UUID, v int64, _ []domain.EncryptedItem) (domain.SyncResult, error) {
	return domain.SyncResult{CurrentServerVersion: v + 1}, nil
}

func (m *memVaultRepo) VerifyOwnership(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return m.owned, nil
}

func (m *memVaultRepo) Save(_ context.Context, info domain.BlobInfo, data []byte) error {
	m.infos[info.ItemID] = info
	m.blobs[info.ItemID] = data
	return nil
}

func (m *memVaultRepo) Load(_ context.Context, id uuid.UUID) (domain.BlobInfo, []byte, error) {
	info, ok := m.infos[id]
	if !ok {
		return domain.BlobInfo{}, nil, domain.ErrItemNotFound
	}
	return info, m.blobs[id], nil
}

func TestAuthAndVaultUsecase(t *testing.T) {
	ctx := context.Background()
	users := &memUserRepo{users: make(map[string]domain.User)}
	authUC := usecase.NewAuthService(users, "test_secret", time.Hour)

	salt := []byte("0123456789abcdef")
	authKey := []byte("derived_auth_key_32_bytes_long!!")

	// Некорректные данные регистрации
	_, err := authUC.Register(ctx, "ab", authKey, salt)
	assert.ErrorIs(t, err, domain.ErrInvalidCredentials)

	// Успешная регистрация и повторная попытка
	tok, err := authUC.Register(ctx, "alice", authKey, salt)
	require.NoError(t, err)
	assert.NotEmpty(t, tok.AccessToken)

	_, err = authUC.Register(ctx, "alice", authKey, salt)
	assert.ErrorIs(t, err, domain.ErrUserAlreadyExists)

	// Проверка соли, входа и парсинга JWT
	gotSalt, err := authUC.GetSalt(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, salt, gotSalt)

	loginTok, err := authUC.Login(ctx, "alice", authKey)
	require.NoError(t, err)
	uid, err := authUC.ParseToken(loginTok.AccessToken)
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, uid)

	_, err = authUC.Login(ctx, "alice", []byte("wrong_key"))
	assert.ErrorIs(t, err, domain.ErrInvalidCredentials)

	_, err = authUC.ParseToken("invalid.jwt.token")
	assert.Error(t, err)

	// Проверка VaultService (лимиты, владение и SHA-256)
	vRepo := &memVaultRepo{
		owned: true,
		blobs: make(map[uuid.UUID][]byte),
		infos: make(map[uuid.UUID]domain.BlobInfo),
	}
	vaultUC := usecase.NewVaultService(vRepo, vRepo, 1024)

	itemID := uuid.New()
	payload := []byte("encrypted binary content")
	sum := sha256.Sum256(payload)

	// Превышение лимита размера
	err = vaultUC.SaveBlob(ctx, uid, domain.BlobInfo{ItemID: itemID, SizeBytes: 2048, ChecksumSHA256: sum[:]}, payload)
	assert.ErrorIs(t, err, domain.ErrBlobTooLarge)

	// Неверная контрольная сумма
	err = vaultUC.SaveBlob(ctx, uid, domain.BlobInfo{ItemID: itemID, SizeBytes: int64(len(payload)), ChecksumSHA256: []byte("bad_sum")}, payload)
	assert.ErrorIs(t, err, domain.ErrChecksumMismatch)

	// Успешное сохранение и чтение
	require.NoError(t, vaultUC.SaveBlob(ctx, uid, domain.BlobInfo{ItemID: itemID, SizeBytes: int64(len(payload)), ChecksumSHA256: sum[:]}, payload))
	_, loaded, err := vaultUC.LoadBlob(ctx, uid, itemID)
	require.NoError(t, err)
	assert.Equal(t, payload, loaded)

	// Попытка доступа чужого пользователя
	vRepo.owned = false
	_, _, err = vaultUC.LoadBlob(ctx, uuid.New(), itemID)
	assert.ErrorIs(t, err, domain.ErrItemNotFound)
}
