package grpcserver

import (
	"bytes"
	"errors"
	"io"

	"github.com/google/uuid"
	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/internal/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const blobChunkSize = 64 * 1024

// UploadBlob принимает зашифрованный бинарный файл потоком чанков.
func (h *VaultHandler) UploadBlob(stream grpc.ClientStreamingServer[pb.UploadBlobRequest, pb.UploadBlobResponse]) error {
	ctx := stream.Context()
	uid, ok := UserIDFromContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "unauthorized")
	}

	firstMsg, err := stream.Recv()
	if err != nil {
		return status.Error(codes.InvalidArgument, "missing metadata packet")
	}
	meta := firstMsg.GetMetadata()
	if meta == nil {
		return status.Error(codes.InvalidArgument, "first packet must contain metadata")
	}
	if meta.GetTotalSize() > h.maxBlobBytes {
		return status.Error(codes.ResourceExhausted, domain.ErrBlobTooLarge.Error())
	}

	itemID, err := uuid.Parse(meta.GetItemId())
	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid item_id")
	}

	var buf bytes.Buffer
	if meta.GetTotalSize() > 0 {
		buf.Grow(int(meta.GetTotalSize()))
	}

	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return status.Error(codes.Internal, "stream receive error")
		}

		chunk := msg.GetChunk()
		if int64(buf.Len()+len(chunk)) > h.maxBlobBytes {
			return status.Error(codes.ResourceExhausted, domain.ErrBlobTooLarge.Error())
		}
		_, _ = buf.Write(chunk)
	}

	info := domain.BlobInfo{
		ItemID:         itemID,
		ChecksumSHA256: meta.GetChecksumSha256(),
		SizeBytes:      int64(buf.Len()),
	}

	if err := h.vault.SaveBlob(ctx, uid, info, buf.Bytes()); err != nil {
		return mapBlobError(err)
	}

	return stream.SendAndClose(pb.UploadBlobResponse_builder{
		ItemId:        itemID.String(),
		ReceivedBytes: info.SizeBytes,
	}.Build())
}

// DownloadBlob отдает зашифрованный бинарный файл потоком чанков по 64 КБ.
func (h *VaultHandler) DownloadBlob(req *pb.DownloadBlobRequest, stream grpc.ServerStreamingServer[pb.DownloadBlobResponse]) error {
	ctx := stream.Context()
	uid, ok := UserIDFromContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "unauthorized")
	}

	itemID, err := uuid.Parse(req.GetItemId())
	if err != nil {
		return status.Error(codes.InvalidArgument, "invalid item_id")
	}

	info, data, err := h.vault.LoadBlob(ctx, uid, itemID)
	if err != nil {
		return mapBlobError(err)
	}

	metaResp := pb.DownloadBlobResponse_builder{
		Metadata: pb.BlobMetadata_builder{
			ItemId:         info.ItemID.String(),
			ChecksumSha256: info.ChecksumSHA256,
			TotalSize:      info.SizeBytes,
		}.Build(),
	}.Build()

	if err := stream.Send(metaResp); err != nil {
		return err
	}

	for offset := 0; offset < len(data); offset += blobChunkSize {
		end := min(offset+blobChunkSize, len(data))
		chunkResp := pb.DownloadBlobResponse_builder{
			Chunk: data[offset:end],
		}.Build()
		if err := stream.Send(chunkResp); err != nil {
			return err
		}
	}

	return nil
}

func mapBlobError(err error) error {
	switch {
	case errors.Is(err, domain.ErrItemNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrBlobTooLarge):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, domain.ErrChecksumMismatch):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, "blob operation failed")
	}
}
