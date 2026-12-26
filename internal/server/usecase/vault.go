package usecase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/domain"
)

// VaultService координирует синхронизацию записей и работу с зашифрованными бинарными объектами.
type VaultService struct {
	vault        domain.VaultRepository
	blobs        domain.BlobStorage
	maxBlobBytes int64
}

// NewVaultService создаёт экземпляр сервиса управления хранилищем.
func NewVaultService(vault domain.VaultRepository, blobs domain.BlobStorage, maxBlobBytes int64) *VaultService {
	return &VaultService{
		vault:        vault,
		blobs:        blobs,
		maxBlobBytes: maxBlobBytes,
	}
}

// Sync выполняет дельта-синхронизацию записей пользователя с разрешением конфликтов версий.
func (s *VaultService) Sync(
	ctx context.Context,
	userID uuid.UUID,
	lastKnownVersion int64,
	changes []domain.EncryptedItem,
) (domain.SyncResult, error) {
	return s.vault.Sync(ctx, userID, lastKnownVersion, changes)
}

// SaveBlob проверяет права доступа, лимит размера и SHA-256 контрольную сумму бинарного объекта перед сохранением.
func (s *VaultService) SaveBlob(ctx context.Context, userID uuid.UUID, info domain.BlobInfo, data []byte) error {
	if int64(len(data)) > s.maxBlobBytes || info.SizeBytes > s.maxBlobBytes {
		return domain.ErrBlobTooLarge
	}

	ok, err := s.vault.VerifyOwnership(ctx, userID, info.ItemID)
	if err != nil {
		return fmt.Errorf("verify item ownership: %w", err)
	}
	if !ok {
		return domain.ErrItemNotFound
	}

	sum := sha256.Sum256(data)
	if !bytes.Equal(sum[:], info.ChecksumSHA256) {
		return domain.ErrChecksumMismatch
	}

	info.SizeBytes = int64(len(data))
	return s.blobs.Save(ctx, info, data)
}

// LoadBlob проверяет права доступа пользователя и возвращает метаданные и содержимое бинарного файла.
func (s *VaultService) LoadBlob(ctx context.Context, userID, itemID uuid.UUID) (domain.BlobInfo, []byte, error) {
	ok, err := s.vault.VerifyOwnership(ctx, userID, itemID)
	if err != nil {
		return domain.BlobInfo{}, nil, fmt.Errorf("verify item ownership: %w", err)
	}
	if !ok {
		return domain.BlobInfo{}, nil, domain.ErrItemNotFound
	}

	return s.blobs.Load(ctx, itemID)
}
