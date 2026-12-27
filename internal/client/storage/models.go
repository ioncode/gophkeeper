// Package storage реализует локальное офлайн-хранилище секретов и сессии клиента поверх bbolt.
package storage

import (
	"os"
	"time"

	"github.com/ioncode/gophkeeper/internal/domain"
)

const (
	// DBFileMode задаёт строгие права доступа к локальному файлу базы секретов (только владелец).
	DBFileMode os.FileMode = 0o600
	// DBOpenTimeout определяет максимальное время ожидания блокировки файла bbolt.
	DBOpenTimeout = 2 * time.Second
)

var (
	bucketSession = []byte("session")
	bucketItems   = []byte("items")
	bucketBlobs   = []byte("blobs")

	keySessionData = []byte("current")
)

// Session хранит параметры текущей сессии пользователя в локальном файле.
type Session struct {
	Login            string    `json:"login"`
	KDFSalt          []byte    `json:"kdf_salt"`
	AccessToken      string    `json:"access_token"`
	LastKnownVersion int64     `json:"last_known_version"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// LocalItem представляет запись хранилища в локальной базе клиента.
type LocalItem struct {
	domain.EncryptedItem
	Dirty bool `json:"dirty"`
}
