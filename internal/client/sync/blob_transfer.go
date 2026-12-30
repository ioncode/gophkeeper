package syncclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/internal/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// SyncItems отправляет локальные изменения на сервер и получает актуальные обновления и конфликты.
func (c *GRPCClient) SyncItems(
	ctx context.Context,
	token string,
	lastKnownVersion int64,
	changes []domain.EncryptedItem,
) (domain.SyncResult, error) {
	pbChanges := make([]*pb.VaultItem, 0, len(changes))
	for _, ch := range changes {
		pbChanges = append(pbChanges, pb.VaultItem_builder{
			Id:               ch.ID.String(),
			Type:             pb.ItemType(ch.Type),
			TitleEncrypted:   ch.TitleEncrypted,
			PayloadEncrypted: ch.PayloadEncrypted,
			MetaEncrypted:    ch.MetaEncrypted,
			Version:          ch.Version,
			Revision:         ch.Revision,
			IsDeleted:        ch.IsDeleted,
			UpdatedAt:        timestamppb.New(ch.UpdatedAt),
		}.Build())
	}

	resp, err := c.vault.Sync(withAuthToken(ctx, token), pb.SyncRequest_builder{
		LastKnownVersion: lastKnownVersion,
		Changes:          pbChanges,
	}.Build())
	if err != nil {
		return domain.SyncResult{}, fmt.Errorf("rpc sync: %w", err)
	}

	updates, err := parseProtoItems(resp.GetUpdates())
	if err != nil {
		return domain.SyncResult{}, err
	}
	conflicts, err := parseProtoItems(resp.GetConflicts())
	if err != nil {
		return domain.SyncResult{}, err
	}

	return domain.SyncResult{
		CurrentServerVersion: resp.GetCurrentServerVersion(),
		Updates:              updates,
		Conflicts:            conflicts,
	}, nil
}

// UploadBlob отправляет зашифрованный бинарный файл на сервер потоком чанков.
func (c *GRPCClient) UploadBlob(ctx context.Context, token string, itemID uuid.UUID, encryptedData []byte) error {
	stream, err := c.vault.UploadBlob(withAuthToken(ctx, token))
	if err != nil {
		return fmt.Errorf("open upload stream: %w", err)
	}

	sum := sha256.Sum256(encryptedData)
	metaReq := pb.UploadBlobRequest_builder{
		Metadata: pb.BlobMetadata_builder{
			ItemId:         itemID.String(),
			ChecksumSha256: sum[:],
			TotalSize:      int64(len(encryptedData)),
		}.Build(),
	}.Build()

	if err := stream.Send(metaReq); err != nil {
		return fmt.Errorf("send blob metadata: %w", err)
	}

	for offset := 0; offset < len(encryptedData); offset += BlobChunkSize {
		end := min(offset+BlobChunkSize, len(encryptedData))
		chunkReq := pb.UploadBlobRequest_builder{
			Chunk: encryptedData[offset:end],
		}.Build()
		if sendErr := stream.Send(chunkReq); sendErr != nil {
			return fmt.Errorf("send blob chunk: %w", sendErr)
		}
	}

	if _, err := stream.CloseAndRecv(); err != nil {
		return fmt.Errorf("finish upload stream: %w", err)
	}
	return nil
}

// DownloadBlob скачивает зашифрованный бинарный файл с сервера потоком чанков и сверяет SHA-256.
func (c *GRPCClient) DownloadBlob(ctx context.Context, token string, itemID uuid.UUID) ([]byte, error) {
	stream, err := c.vault.DownloadBlob(withAuthToken(ctx, token), pb.DownloadBlobRequest_builder{
		ItemId: itemID.String(),
	}.Build())
	if err != nil {
		return nil, fmt.Errorf("open download stream: %w", err)
	}

	firstMsg, err := stream.Recv()
	if err != nil {
		return nil, fmt.Errorf("receive blob metadata: %w", err)
	}
	meta := firstMsg.GetMetadata()
	if meta == nil {
		return nil, errors.New("missing metadata in first stream packet")
	}

	var buf bytes.Buffer
	if meta.GetTotalSize() > 0 {
		buf.Grow(int(meta.GetTotalSize()))
	}

	for {
		msg, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return nil, fmt.Errorf("receive blob chunk: %w", recvErr)
		}
		_, _ = buf.Write(msg.GetChunk())
	}

	data := buf.Bytes()
	sum := sha256.Sum256(data)
	if !bytes.Equal(sum[:], meta.GetChecksumSha256()) {
		return nil, domain.ErrChecksumMismatch
	}

	return data, nil
}

func parseProtoItems(raw []*pb.VaultItem) ([]domain.EncryptedItem, error) {
	res := make([]domain.EncryptedItem, 0, len(raw))
	for _, p := range raw {
		id, err := uuid.Parse(p.GetId())
		if err != nil {
			return nil, fmt.Errorf("parse item uuid %q: %w", p.GetId(), err)
		}
		res = append(res, domain.EncryptedItem{
			ID:               id,
			Type:             domain.ItemType(p.GetType()),
			TitleEncrypted:   p.GetTitleEncrypted(),
			PayloadEncrypted: p.GetPayloadEncrypted(),
			MetaEncrypted:    p.GetMetaEncrypted(),
			Version:          p.GetVersion(),
			Revision:         p.GetRevision(),
			IsDeleted:        p.GetIsDeleted(),
			UpdatedAt:        p.GetUpdatedAt().AsTime(),
		})
	}
	return res, nil
}
