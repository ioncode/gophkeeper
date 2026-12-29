package storage_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoltStoreOperations(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "store_unit.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	_, err = store.LoadSession()
	assert.ErrorIs(t, err, storage.ErrSessionNotFound)

	sess := storage.Session{
		Login:            "dave",
		KDFSalt:          []byte("0123456789abcdef"),
		AccessToken:      "jwt_token",
		LastKnownVersion: 5,
		UpdatedAt:        time.Now().UTC(),
	}
	require.NoError(t, store.SaveSession(sess))

	gotSess, err := store.LoadSession()
	require.NoError(t, err)
	assert.Equal(t, "dave", gotSess.Login)
	assert.Equal(t, int64(5), gotSess.LastKnownVersion)

	id1 := uuid.New()
	id2 := uuid.New()

	require.NoError(t, store.ApplyRemoteUpdates([]domain.EncryptedItem{
		{ID: id1, Type: domain.ItemTypeText, TitleEncrypted: []byte("t1"), Version: 1, Revision: 1},
		{ID: id2, Type: domain.ItemTypeCard, TitleEncrypted: []byte("t2"), Version: 2, Revision: 1},
	}))

	active, err := store.ListActive()
	require.NoError(t, err)
	assert.Len(t, active, 2)

	dirty, err := store.ListDirty()
	require.NoError(t, err)
	assert.Empty(t, dirty)

	require.NoError(t, store.PutBlob(id1, []byte("encrypted_blob")))
	blob, err := store.GetBlob(id1)
	require.NoError(t, err)
	assert.Equal(t, []byte("encrypted_blob"), blob)

	require.NoError(t, store.ResetVaultData())
	activeAfterReset, err := store.ListActive()
	require.NoError(t, err)
	assert.Empty(t, activeAfterReset)

	_, err = store.GetBlob(id1)
	assert.ErrorIs(t, err, domain.ErrItemNotFound)
}
