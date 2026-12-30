package syncclient_test

import (
	"context"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/domain"
	grpcserver "github.com/ioncode/gophkeeper/internal/server/delivery/grpc"
	"github.com/ioncode/gophkeeper/internal/server/usecase"
	"github.com/ioncode/gophkeeper/internal/tlsutil"
	"github.com/ioncode/ulog/v3/adapters/uzerolog"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memUsers struct {
	byLogin map[string]domain.User
}

func (m *memUsers) Create(_ context.Context, u domain.User) (domain.User, error) {
	u.ID = uuid.New()
	m.byLogin[u.Login] = u
	return u, nil
}

func (m *memUsers) GetByLogin(_ context.Context, login string) (domain.User, error) {
	u, ok := m.byLogin[login]
	if !ok {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

type memVault struct {
	ver   int64
	items map[uuid.UUID]domain.EncryptedItem
	blobs map[uuid.UUID][]byte
	infos map[uuid.UUID]domain.BlobInfo
}

func (m *memVault) Sync(_ context.Context, _ uuid.UUID, lastVer int64, changes []domain.EncryptedItem) (domain.SyncResult, error) {
	for _, ch := range changes {
		m.ver++
		ch.Version = m.ver
		m.items[ch.ID] = ch
	}
	var updates []domain.EncryptedItem
	for _, it := range m.items {
		if it.Version > lastVer {
			updates = append(updates, it)
		}
	}
	return domain.SyncResult{CurrentServerVersion: m.ver, Updates: updates}, nil
}

func (m *memVault) VerifyOwnership(_ context.Context, _, id uuid.UUID) (bool, error) {
	_, ok := m.items[id]
	return ok, nil
}

func (m *memVault) Save(_ context.Context, info domain.BlobInfo, data []byte) error {
	m.infos[info.ItemID] = info
	m.blobs[info.ItemID] = data
	return nil
}

func (m *memVault) Load(_ context.Context, id uuid.UUID) (domain.BlobInfo, []byte, error) {
	info, ok := m.infos[id]
	if !ok {
		return domain.BlobInfo{}, nil, domain.ErrItemNotFound
	}
	return info, m.blobs[id], nil
}

func TestVaultManagerSyncUnit(t *testing.T) {
	ctx := t.Context()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = lis.Close() }()

	uRepo := &memUsers{byLogin: make(map[string]domain.User)}
	vRepo := &memVault{
		items: make(map[uuid.UUID]domain.EncryptedItem),
		blobs: make(map[uuid.UUID][]byte),
		infos: make(map[uuid.UUID]domain.BlobInfo),
	}
	authUC := usecase.NewAuthService(uRepo, "unit_sync_secret", time.Hour)
	vaultUC := usecase.NewVaultService(vRepo, vRepo, 1024*1024)

	log := uzerolog.NewZerologAdapter(zerolog.Nop())
	srv := grpcserver.NewServer(authUC, vaultUC, authUC, 1024*1024, nil, log)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	store, err := storage.Open(filepath.Join(t.TempDir(), "unit.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	cli, err := syncclient.NewGRPCClient(lis.Addr().String(), false, true, "")
	require.NoError(t, err)
	defer func() { _ = cli.Close() }()

	mgr := syncclient.NewVaultManager(store, cli)
	require.NoError(t, mgr.Register(ctx, "charlie", "UnitMasterPass2026"))

	_, err = mgr.SaveStructured(uuid.Nil, domain.ItemTypeText, "Note", domain.TextPayload{Content: "abc"}, "meta")
	require.NoError(t, err)

	binID, err := mgr.SaveBinary(uuid.Nil, "File", []byte("binary_data_123"), "bin_meta")
	require.NoError(t, err)

	conflicts, err := mgr.Sync(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, conflicts)

	// Удаляем локальный кэш блоба и проверяем автоматическую докачку с сервера
	require.NoError(t, store.DeleteBlob(binID))
	gotBin, err := mgr.GetDecryptedBinary(ctx, binID)
	require.NoError(t, err)
	assert.Equal(t, []byte("binary_data_123"), gotBin)

	// Повторный вход и удаление записи
	require.NoError(t, mgr.Login(ctx, "charlie", "UnitMasterPass2026"))
	require.NoError(t, mgr.Delete(binID))
	_, err = mgr.Sync(ctx)
	require.NoError(t, err)
}

func TestGRPCClientTLSWithCACert(t *testing.T) {
	ctx := t.Context()

	tlsCfg, err := tlsutil.NewSelfSignedConfig("127.0.0.1:0")
	require.NoError(t, err)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = lis.Close() }()

	uRepo := &memUsers{byLogin: make(map[string]domain.User)}
	vRepo := &memVault{
		items: make(map[uuid.UUID]domain.EncryptedItem),
		blobs: make(map[uuid.UUID][]byte),
		infos: make(map[uuid.UUID]domain.BlobInfo),
	}
	authUC := usecase.NewAuthService(uRepo, "tls_unit_secret", time.Hour)
	vaultUC := usecase.NewVaultService(vRepo, vRepo, 1024*1024)

	log := uzerolog.NewZerologAdapter(zerolog.Nop())
	srv := grpcserver.NewServer(authUC, vaultUC, authUC, 1024*1024, tlsCfg, log)
	go func() {
		_ = srv.Serve(lis)
	}()
	defer srv.Stop()

	// Сохраняем публичный сертификат сервера в PEM-файл
	caFile := filepath.Join(t.TempDir(), "server_ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: tlsCfg.Certificates[0].Certificate[0],
	})
	require.NoError(t, os.WriteFile(caFile, pemBytes, 0o600))

	// 1. Клиент без CA-сертификата и без skipTLSVerify должен отклонить самоподписанный сертификат
	untrustedCli, err := syncclient.NewGRPCClient(lis.Addr().String(), true, false, "")
	require.NoError(t, err)
	defer func() { _ = untrustedCli.Close() }()

	_, err = untrustedCli.GetSalt(ctx, "nobody")
	require.Error(t, err)

	// 2. Клиент с переданным CA-сертификатом успешно проходит проверку TLS 1.3
	trustedCli, err := syncclient.NewGRPCClient(lis.Addr().String(), true, false, caFile)
	require.NoError(t, err)
	defer func() { _ = trustedCli.Close() }()

	token, err := trustedCli.Register(ctx, "tls_user", []byte("auth_key_32_bytes_secret_value!!"), []byte("0123456789abcdef"))
	require.NoError(t, err)
	assert.NotEmpty(t, token)
}
