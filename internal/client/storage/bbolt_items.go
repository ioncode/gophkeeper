package storage

import (
	"fmt"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/domain"
	bolt "go.etcd.io/bbolt"
)

// PutItem сохраняет или обновляет зашифрованную запись в локальной базе клиента.
func (s *BoltStore) PutItem(item LocalItem) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("marshal local item: %w", err)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketItems).Put([]byte(item.ID.String()), raw)
	})
}

// GetItem возвращает запись из локального хранилища по её UUID.
func (s *BoltStore) GetItem(id uuid.UUID) (LocalItem, error) {
	var item LocalItem
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketItems).Get([]byte(id.String()))
		if raw == nil {
			return domain.ErrItemNotFound
		}
		return json.Unmarshal(raw, &item)
	})
	return item, err
}

// ListActive возвращает все локальные записи, не помеченные как удалённые.
func (s *BoltStore) ListActive() ([]LocalItem, error) {
	var result []LocalItem
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketItems).ForEach(func(_, v []byte) error {
			var item LocalItem
			if err := json.Unmarshal(v, &item); err != nil {
				return err
			}
			if !item.IsDeleted {
				result = append(result, item)
			}
			return nil
		})
	})
	return result, err
}

// ListDirty возвращает все записи, изменённые офлайн и ожидающие отправки на сервер.
func (s *BoltStore) ListDirty() ([]domain.EncryptedItem, error) {
	var dirty []domain.EncryptedItem
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketItems).ForEach(func(_, v []byte) error {
			var item LocalItem
			if err := json.Unmarshal(v, &item); err != nil {
				return err
			}
			if item.Dirty {
				dirty = append(dirty, item.EncryptedItem)
			}
			return nil
		})
	})
	return dirty, err
}

// ApplyRemoteUpdates сохраняет актуальные версии записей с сервера и сбрасывает флаг Dirty.
func (s *BoltStore) ApplyRemoteUpdates(items []domain.EncryptedItem) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketItems)
		for _, item := range items {
			raw, err := json.Marshal(LocalItem{
				EncryptedItem: item,
				Dirty:         false,
			})
			if err != nil {
				return fmt.Errorf("marshal synced item %s: %w", item.ID, err)
			}
			if err := b.Put([]byte(item.ID.String()), raw); err != nil {
				return err
			}
		}
		return nil
	})
}

// PutBlob сохраняет зашифрованный бинарный файл в локальный кэш.
func (s *BoltStore) PutBlob(itemID uuid.UUID, encryptedData []byte) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketBlobs).Put([]byte(itemID.String()), encryptedData)
	})
}

// GetBlob извлекает зашифрованный бинарный файл из локального кэша.
func (s *BoltStore) GetBlob(itemID uuid.UUID) ([]byte, error) {
	var data []byte
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketBlobs).Get([]byte(itemID.String()))
		if raw == nil {
			return domain.ErrItemNotFound
		}
		data = append([]byte(nil), raw...)
		return nil
	})
	return data, err
}

// DeleteBlob удаляет зашифрованный бинарный файл из локального кэша.
func (s *BoltStore) DeleteBlob(itemID uuid.UUID) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketBlobs).Delete([]byte(itemID.String()))
	})
}
