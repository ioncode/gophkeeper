package grpcserver_test

import (
	"context"
	"crypto/sha256"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/internal/domain"
	grpcserver "github.com/ioncode/gophkeeper/internal/server/delivery/grpc"
	"github.com/ioncode/gophkeeper/internal/server/usecase"
	"github.com/ioncode/ulog/v3/adapters/uzerolog"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type stubUserRepo struct {
	user domain.User
}

func (s *stubUserRepo) Create(_ context.Context, u domain.User) (domain.User, error) {
	u.ID = uuid.New()
	s.user = u
	return u, nil
}

func (s *stubUserRepo) GetByLogin(_ context.Context, login string) (domain.User, error) {
	if s.user.Login != login {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	return s.user, nil
}

type stubVaultRepo struct {
	blobs map[uuid.UUID][]byte
	infos map[uuid.UUID]domain.BlobInfo
}

func (s *stubVaultRepo) Sync(_ context.Context, _ uuid.UUID, v int64, changes []domain.EncryptedItem) (domain.SyncResult, error) {
	return domain.SyncResult{
		CurrentServerVersion: v + int64(len(changes)),
		Updates:              changes,
	}, nil
}

func (s *stubVaultRepo) VerifyOwnership(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return true, nil
}

func (s *stubVaultRepo) Save(_ context.Context, info domain.BlobInfo, data []byte) error {
	s.infos[info.ItemID] = info
	s.blobs[info.ItemID] = data
	return nil
}

func (s *stubVaultRepo) Load(_ context.Context, id uuid.UUID) (domain.BlobInfo, []byte, error) {
	info, ok := s.infos[id]
	if !ok {
		return domain.BlobInfo{}, nil, domain.ErrItemNotFound
	}
	return info, s.blobs[id], nil
}

func TestGRPCServerHandlersAndInterceptors(t *testing.T) {
	ctx := t.Context()
	lis := bufconn.Listen(1024 * 1024)
	defer func() { _ = lis.Close() }()

	uRepo := &stubUserRepo{}
	vRepo := &stubVaultRepo{
		blobs: make(map[uuid.UUID][]byte),
		infos: make(map[uuid.UUID]domain.BlobInfo),
	}
	authUC := usecase.NewAuthService(uRepo, "grpc_unit_secret", time.Hour)
	vaultUC := usecase.NewVaultService(vRepo, vRepo, 1024*1024)

	log := uzerolog.NewZerologAdapter(zerolog.Nop())
	srv := grpcserver.NewServer(authUC, vaultUC, authUC, 1024*1024, nil, log)
	go func() {
		_ = srv.Serve(lis)
	}()
	defer srv.Stop()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	authCli := pb.NewAuthServiceClient(conn)
	vaultCli := pb.NewVaultServiceClient(conn)

	// 1. Запрос без токена должен отклоняться перехватчиком
	_, err = vaultCli.Sync(ctx, pb.SyncRequest_builder{}.Build())
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	// 2. Регистрация, получение соли и вход
	salt := []byte("0123456789abcdef")
	authKey := []byte("auth_key_32_bytes_secret_value!!")
	regResp, err := authCli.Register(ctx, pb.RegisterRequest_builder{
		Login:   "bob",
		AuthKey: authKey,
		KdfSalt: salt,
	}.Build())
	require.NoError(t, err)
	assert.NotEmpty(t, regResp.GetAccessToken())

	saltResp, err := authCli.GetSalt(ctx, pb.GetSaltRequest_builder{Login: "bob"}.Build())
	require.NoError(t, err)
	assert.Equal(t, salt, saltResp.GetKdfSalt())

	loginResp, err := authCli.Login(ctx, pb.LoginRequest_builder{Login: "bob", AuthKey: authKey}.Build())
	require.NoError(t, err)

	authCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+loginResp.GetAccessToken())

	// 3. Синхронизация записи
	itemID := uuid.New()
	syncResp, err := vaultCli.Sync(authCtx, pb.SyncRequest_builder{
		LastKnownVersion: 0,
		Changes: []*pb.VaultItem{
			pb.VaultItem_builder{
				Id:             itemID.String(),
				Type:           pb.ItemType_ITEM_TYPE_TEXT,
				TitleEncrypted: []byte("enc_title"),
			}.Build(),
		},
	}.Build())
	require.NoError(t, err)
	assert.Equal(t, int64(1), syncResp.GetCurrentServerVersion())

	// 4. Потоковая загрузка и выгрузка блоба (StreamAuthInterceptor + UploadBlob + DownloadBlob)
	blobData := make([]byte, 150*1024)
	sum := sha256.Sum256(blobData)

	upStream, err := vaultCli.UploadBlob(authCtx)
	require.NoError(t, err)
	require.NoError(t, upStream.Send(pb.UploadBlobRequest_builder{
		Metadata: pb.BlobMetadata_builder{
			ItemId:         itemID.String(),
			ChecksumSha256: sum[:],
			TotalSize:      int64(len(blobData)),
		}.Build(),
	}.Build()))
	require.NoError(t, upStream.Send(pb.UploadBlobRequest_builder{
		Chunk: blobData,
	}.Build()))
	upResp, err := upStream.CloseAndRecv()
	require.NoError(t, err)
	assert.Equal(t, int64(len(blobData)), upResp.GetReceivedBytes())

	downStream, err := vaultCli.DownloadBlob(authCtx, pb.DownloadBlobRequest_builder{ItemId: itemID.String()}.Build())
	require.NoError(t, err)
	first, err := downStream.Recv()
	require.NoError(t, err)
	assert.Equal(t, int64(len(blobData)), first.GetMetadata().GetTotalSize())
}
