package domain

import (
	"context"

	"github.com/google/uuid"
)

// UserRepository определяет контракт хранения и поиска учетных записей пользователей.
type UserRepository interface {
	// Create сохраняет нового пользователя в хранилище.
	Create(ctx context.Context, user User) (User, error)
	// GetByLogin возвращает пользователя по уникальному логину.
	GetByLogin(ctx context.Context, login string) (User, error)
}

// SyncResult содержит результат выполнения транзакционной синхронизации на сервере.
type SyncResult struct {
	CurrentServerVersion int64
	Updates              []EncryptedItem
	Conflicts            []EncryptedItem
}

// VaultRepository определяет контракт хранения и синхронизации зашифрованных записей.
type VaultRepository interface {
	// Sync атомарно применяет изменения клиента и возвращает обновления с сервера.
	Sync(ctx context.Context, userID uuid.UUID, lastKnownVersion int64, changes []EncryptedItem) (SyncResult, error)
	// VerifyOwnership проверяет, принадлежит ли запись указанному пользователю.
	VerifyOwnership(ctx context.Context, userID, itemID uuid.UUID) (bool, error)
}

// BlobStorage определяет контракт хранения и потокового чтения зашифрованных бинарных файлов.
type BlobStorage interface {
	// Save сохраняет бинарные данные и их метаданные для указанной записи.
	Save(ctx context.Context, info BlobInfo, data []byte) error
	// Load возвращает метаданные и содержимое бинарного объекта.
	Load(ctx context.Context, itemID uuid.UUID) (BlobInfo, []byte, error)
}
