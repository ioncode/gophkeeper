package grpcserver

import (
	"context"

	"github.com/google/uuid"
	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/ioncode/ulog/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// VaultUsecase определяет интерфейс бизнес-логики синхронизации и работы с блобами.
type VaultUsecase interface {
	Sync(ctx context.Context, userID uuid.UUID, lastKnownVersion int64, changes []domain.EncryptedItem) (domain.SyncResult, error)
	SaveBlob(ctx context.Context, userID uuid.UUID, info domain.BlobInfo, data []byte) error
	LoadBlob(ctx context.Context, userID, itemID uuid.UUID) (domain.BlobInfo, []byte, error)
}

// VaultHandler реализует gRPC-сервис pb.VaultServiceServer.
type VaultHandler struct {
	pb.UnimplementedVaultServiceServer
	vault        VaultUsecase
	maxBlobBytes int64
	log          ulog.Logger
}

// NewVaultHandler создаёт экземпляр gRPC-обработчика хранилища секретов.
func NewVaultHandler(vault VaultUsecase, maxBlobBytes int64, log ulog.Logger) *VaultHandler {
	return &VaultHandler{
		vault:        vault,
		maxBlobBytes: maxBlobBytes,
		log:          log,
	}
}

// Sync выполняет двустороннюю синхронизацию записей пользователя.
func (h *VaultHandler) Sync(ctx context.Context, req *pb.SyncRequest) (*pb.SyncResponse, error) {
	uid, ok := UserIDFromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "unauthorized")
	}

	changes := make([]domain.EncryptedItem, 0, len(req.GetChanges()))
	for _, raw := range req.GetChanges() {
		item, err := protoToDomainItem(raw)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		item.UserID = uid
		changes = append(changes, item)
	}

	res, err := h.vault.Sync(ctx, uid, req.GetLastKnownVersion(), changes)
	if err != nil {
		h.log.Error("vault sync error", err)
		return nil, status.Error(codes.Internal, "sync failed")
	}

	updates := make([]*pb.VaultItem, 0, len(res.Updates))
	for _, u := range res.Updates {
		updates = append(updates, domainToProtoItem(u))
	}

	conflicts := make([]*pb.VaultItem, 0, len(res.Conflicts))
	for _, c := range res.Conflicts {
		conflicts = append(conflicts, domainToProtoItem(c))
	}

	return pb.SyncResponse_builder{
		CurrentServerVersion: res.CurrentServerVersion,
		Updates:              updates,
		Conflicts:            conflicts,
	}.Build(), nil
}
