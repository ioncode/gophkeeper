package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/goccy/go-json"
	bolt "go.etcd.io/bbolt"
	berrors "go.etcd.io/bbolt/errors"
)

const dirPerm os.FileMode = 0o700

// ErrSessionNotFound возвращается, если локальная сессия пользователя ещё не создана.
var ErrSessionNotFound = errors.New("local session not found")

// BoltStore управляет локальной персистентной базой клиента.
type BoltStore struct {
	db *bolt.DB
}

// Open открывает или создаёт локальный файл bbolt с необходимыми бакетами.
func Open(dbPath string) (*BoltStore, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), dirPerm); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}

	db, err := bolt.Open(dbPath, DBFileMode, &bolt.Options{Timeout: DBOpenTimeout})
	if err != nil {
		return nil, fmt.Errorf("open bbolt database: %w", err)
	}

	err = db.Update(func(tx *bolt.Tx) error {
		for _, b := range [][]byte{bucketSession, bucketItems, bucketBlobs} {
			if _, bErr := tx.CreateBucketIfNotExists(b); bErr != nil {
				return bErr
			}
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init bbolt buckets: %w", err)
	}

	return &BoltStore{db: db}, nil
}

// Close закрывает файл базы данных.
func (s *BoltStore) Close() error {
	return s.db.Close()
}

// SaveSession сохраняет параметры текущей сессии пользователя.
func (s *BoltStore) SaveSession(sess Session) error {
	raw, err := json.Marshal(sess)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketSession).Put(keySessionData, raw)
	})
}

// LoadSession загружает сохранённую сессию пользователя.
func (s *BoltStore) LoadSession() (Session, error) {
	var sess Session
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketSession).Get(keySessionData)
		if raw == nil {
			return ErrSessionNotFound
		}
		return json.Unmarshal(raw, &sess)
	})
	return sess, err
}

// ResetVaultData очищает локальные бакеты записей и бинарных файлов при смене учётной записи.
func (s *BoltStore) ResetVaultData() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		for _, b := range [][]byte{bucketItems, bucketBlobs} {
			if err := tx.DeleteBucket(b); err != nil && !errors.Is(err, berrors.ErrBucketNotFound) {
				return err
			}
			if _, err := tx.CreateBucket(b); err != nil {
				return err
			}
		}
		return nil
	})
}
