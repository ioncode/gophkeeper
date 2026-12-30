package grpcserver

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/internal/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func protoToDomainItem(p *pb.VaultItem) (domain.EncryptedItem, error) {
	id, err := uuid.Parse(p.GetId())
	if err != nil {
		return domain.EncryptedItem{}, fmt.Errorf("invalid item uuid %q: %w", p.GetId(), err)
	}

	updatedAt := time.Now().UTC()
	if p.GetUpdatedAt() != nil {
		updatedAt = p.GetUpdatedAt().AsTime()
	}

	return domain.EncryptedItem{
		ID:               id,
		Type:             domain.ItemType(p.GetType()),
		TitleEncrypted:   p.GetTitleEncrypted(),
		PayloadEncrypted: p.GetPayloadEncrypted(),
		MetaEncrypted:    p.GetMetaEncrypted(),
		Version:          p.GetVersion(),
		Revision:         p.GetRevision(),
		IsDeleted:        p.GetIsDeleted(),
		UpdatedAt:        updatedAt,
	}, nil
}

func domainToProtoItem(d domain.EncryptedItem) *pb.VaultItem {
	return pb.VaultItem_builder{
		Id:               d.ID.String(),
		Type:             pb.ItemType(d.Type),
		TitleEncrypted:   d.TitleEncrypted,
		PayloadEncrypted: d.PayloadEncrypted,
		MetaEncrypted:    d.MetaEncrypted,
		Version:          d.Version,
		Revision:         d.Revision,
		IsDeleted:        d.IsDeleted,
		UpdatedAt:        timestamppb.New(d.UpdatedAt),
	}.Build()
}
