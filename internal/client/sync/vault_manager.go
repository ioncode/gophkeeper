package syncclient

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	"github.com/ioncode/gophkeeper/internal/domain"
)

// DecryptedItem представляет расшифрованную в памяти клиента запись хранилища.
type DecryptedItem struct {
	ID        uuid.UUID
	Type      domain.ItemType
	Title     string
	Payload   []byte
	Meta      string
	Version   int64
	Revision  int32
	UpdatedAt time.Time
	Dirty     bool
}

// VaultManager координирует локальное хранилище, шифрование и синхронизацию с сервером.
type VaultManager struct {
	store  *storage.BoltStore
	client *GRPCClient
	encKey []byte
}

// NewVaultManager создаёт экземпляр клиентского менеджера секретов.
func NewVaultManager(store *storage.BoltStore, client *GRPCClient) *VaultManager {
	return &VaultManager{
		store:  store,
		client: client,
	}
}

// Unlock выводит ключ шифрования из мастер-пароля и сохраняет его только в оперативной памяти.
func (m *VaultManager) Unlock(masterPassword string) error {
	sess, err := m.store.LoadSession()
	if err != nil {
		return err
	}
	keys, err := crypto.DeriveKeys(masterPassword, sess.KDFSalt)
	if err != nil {
		return err
	}
	clear(keys.AuthKey)
	m.encKey = keys.EncKey
	return nil
}

// Register регистрирует нового пользователя, сохраняет сессию и разблокирует локальное хранилище.
func (m *VaultManager) Register(ctx context.Context, login, masterPassword string) error {
	salt, err := crypto.GenerateSalt()
	if err != nil {
		return err
	}
	keys, err := crypto.DeriveKeys(masterPassword, salt)
	if err != nil {
		return err
	}
	defer clear(keys.AuthKey)

	token, err := m.client.Register(ctx, login, keys.AuthKey, salt)
	if err != nil {
		return err
	}

	if prev, prevErr := m.store.LoadSession(); prevErr == nil && prev.Login != "" && prev.Login != login {
		if resetErr := m.store.ResetVaultData(); resetErr != nil {
			return resetErr
		}
	}

	m.encKey = keys.EncKey
	return m.store.SaveSession(storage.Session{
		Login:       login,
		KDFSalt:     salt,
		AccessToken: token,
		UpdatedAt:   time.Now().UTC(),
	})
}

// Login выполняет вход пользователя, обновляет токен сессии и разблокирует хранилище.
func (m *VaultManager) Login(ctx context.Context, login, masterPassword string) error {
	salt, err := m.client.GetSalt(ctx, login)
	if err != nil {
		return err
	}
	keys, err := crypto.DeriveKeys(masterPassword, salt)
	if err != nil {
		return err
	}
	defer clear(keys.AuthKey)

	token, err := m.client.Login(ctx, login, keys.AuthKey)
	if err != nil {
		return err
	}

	var lastVer int64
	if prev, prevErr := m.store.LoadSession(); prevErr == nil {
		if prev.Login == login {
			lastVer = prev.LastKnownVersion
		} else if prev.Login != "" {
			if resetErr := m.store.ResetVaultData(); resetErr != nil {
				return resetErr
			}
		}
	}

	m.encKey = keys.EncKey
	return m.store.SaveSession(storage.Session{
		Login:            login,
		KDFSalt:          salt,
		AccessToken:      token,
		LastKnownVersion: lastVer,
		UpdatedAt:        time.Now().UTC(),
	})
}

// SaveStructured шифрует и сохраняет структурированный секрет (пароль, текст, карту или OTP).
func (m *VaultManager) SaveStructured(id uuid.UUID, itemType domain.ItemType, title string, payloadObj any, meta string) (uuid.UUID, error) {
	if len(m.encKey) == 0 {
		return uuid.Nil, errors.New("vault is locked")
	}
	if id == uuid.Nil {
		id = uuid.New()
	}

	rawPayload, err := json.Marshal(payloadObj)
	if err != nil {
		return uuid.Nil, fmt.Errorf("marshal payload: %w", err)
	}

	encTitle, err := crypto.Encrypt(m.encKey, []byte(title))
	if err != nil {
		return uuid.Nil, err
	}
	encPayload, err := crypto.Encrypt(m.encKey, rawPayload)
	if err != nil {
		return uuid.Nil, err
	}
	encMeta, err := crypto.Encrypt(m.encKey, []byte(meta))
	if err != nil {
		return uuid.Nil, err
	}

	var currentVer int64
	var nextRev int32 = 1
	if existing, getErr := m.store.GetItem(id); getErr == nil {
		currentVer = existing.Version
		nextRev = existing.Revision + 1
	}

	err = m.store.PutItem(storage.LocalItem{
		EncryptedItem: domain.EncryptedItem{
			ID:               id,
			Type:             itemType,
			TitleEncrypted:   encTitle,
			PayloadEncrypted: encPayload,
			MetaEncrypted:    encMeta,
			Version:          currentVer,
			Revision:         nextRev,
			UpdatedAt:        time.Now().UTC(),
		},
		Dirty: true,
	})
	return id, err
}

// SaveBinary шифрует и сохраняет произвольный бинарный файл в локальный кэш для последующей отправки.
func (m *VaultManager) SaveBinary(id uuid.UUID, title string, rawData []byte, meta string) (uuid.UUID, error) {
	if len(m.encKey) == 0 {
		return uuid.Nil, errors.New("vault is locked")
	}
	if id == uuid.Nil {
		id = uuid.New()
	}

	encTitle, err := crypto.Encrypt(m.encKey, []byte(title))
	if err != nil {
		return uuid.Nil, err
	}
	encBlob, err := crypto.Encrypt(m.encKey, rawData)
	if err != nil {
		return uuid.Nil, err
	}
	encMeta, err := crypto.Encrypt(m.encKey, []byte(meta))
	if err != nil {
		return uuid.Nil, err
	}

	if blobErr := m.store.PutBlob(id, encBlob); blobErr != nil {
		return uuid.Nil, blobErr
	}

	var currentVer int64
	var nextRev int32 = 1
	if existing, getErr := m.store.GetItem(id); getErr == nil {
		currentVer = existing.Version
		nextRev = existing.Revision + 1
	}

	err = m.store.PutItem(storage.LocalItem{
		EncryptedItem: domain.EncryptedItem{
			ID:             id,
			Type:           domain.ItemTypeBinary,
			TitleEncrypted: encTitle,
			MetaEncrypted:  encMeta,
			Version:        currentVer,
			Revision:       nextRev,
			UpdatedAt:      time.Now().UTC(),
		},
		Dirty: true,
	})
	return id, err
}

// Delete помечает запись как удалённую для синхронизации с сервером.
func (m *VaultManager) Delete(id uuid.UUID) error {
	item, err := m.store.GetItem(id)
	if err != nil {
		return err
	}
	item.IsDeleted = true
	item.Dirty = true
	item.UpdatedAt = time.Now().UTC()
	if item.Type == domain.ItemTypeBinary {
		_ = m.store.DeleteBlob(id)
	}
	return m.store.PutItem(item)
}

// ListDecrypted возвращает все активные записи из локального хранилища в расшифрованном виде.
func (m *VaultManager) ListDecrypted() ([]DecryptedItem, error) {
	if len(m.encKey) == 0 {
		return nil, errors.New("vault is locked")
	}

	rawItems, err := m.store.ListActive()
	if err != nil {
		return nil, err
	}

	out := make([]DecryptedItem, 0, len(rawItems))
	for _, item := range rawItems {
		titleBytes, err := crypto.Decrypt(m.encKey, item.TitleEncrypted)
		if err != nil {
			return nil, fmt.Errorf("decrypt title %s: %w", item.ID, err)
		}

		var payloadBytes []byte
		if len(item.PayloadEncrypted) > 0 {
			payloadBytes, err = crypto.Decrypt(m.encKey, item.PayloadEncrypted)
			if err != nil {
				return nil, fmt.Errorf("decrypt payload %s: %w", item.ID, err)
			}
		}

		var metaBytes []byte
		if len(item.MetaEncrypted) > 0 {
			metaBytes, err = crypto.Decrypt(m.encKey, item.MetaEncrypted)
			if err != nil {
				return nil, fmt.Errorf("decrypt meta %s: %w", item.ID, err)
			}
		}

		out = append(out, DecryptedItem{
			ID:        item.ID,
			Type:      item.Type,
			Title:     string(titleBytes),
			Payload:   payloadBytes,
			Meta:      string(metaBytes),
			Version:   item.Version,
			Revision:  item.Revision,
			UpdatedAt: item.UpdatedAt,
			Dirty:     item.Dirty,
		})
	}
	return out, nil
}

// GetDecryptedBinary извлекает и расшифровывает бинарный файл (при необходимости докачивает с сервера).
func (m *VaultManager) GetDecryptedBinary(ctx context.Context, id uuid.UUID) ([]byte, error) {
	if len(m.encKey) == 0 {
		return nil, errors.New("vault is locked")
	}

	encData, err := m.store.GetBlob(id)
	if errors.Is(err, domain.ErrItemNotFound) && m.client != nil {
		sess, sErr := m.store.LoadSession()
		if sErr != nil {
			return nil, sErr
		}
		encData, err = m.client.DownloadBlob(ctx, sess.AccessToken, id)
		if err != nil {
			return nil, err
		}
		_ = m.store.PutBlob(id, encData)
	} else if err != nil {
		return nil, err
	}

	return crypto.Decrypt(m.encKey, encData)
}

// Sync синхронизирует локальные изменения с сервером, загружает бинарные блобы и применяет серверные обновления.
func (m *VaultManager) Sync(ctx context.Context) (int, error) {
	sess, err := m.store.LoadSession()
	if err != nil {
		return 0, err
	}

	dirty, err := m.store.ListDirty()
	if err != nil {
		return 0, err
	}

	res, err := m.client.SyncItems(ctx, sess.AccessToken, sess.LastKnownVersion, dirty)
	if err != nil {
		return 0, err
	}

	if err := m.store.ApplyRemoteUpdates(res.Updates); err != nil {
		return 0, err
	}
	if len(res.Conflicts) > 0 {
		if err := m.store.ApplyRemoteUpdates(res.Conflicts); err != nil {
			return len(res.Conflicts), err
		}
	}

	sess.LastKnownVersion = res.CurrentServerVersion
	sess.UpdatedAt = time.Now().UTC()
	if err := m.store.SaveSession(sess); err != nil {
		return len(res.Conflicts), err
	}

	for _, item := range dirty {
		if item.Type == domain.ItemTypeBinary && !item.IsDeleted {
			encBlob, bErr := m.store.GetBlob(item.ID)
			if bErr == nil {
				if upErr := m.client.UploadBlob(ctx, sess.AccessToken, item.ID, encBlob); upErr != nil {
					if stored, gErr := m.store.GetItem(item.ID); gErr == nil {
						stored.Dirty = true
						_ = m.store.PutItem(stored)
					}
					return len(res.Conflicts), upErr
				}
			}
		}
	}

	return len(res.Conflicts), nil
}
