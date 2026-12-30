package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// VaultRepo реализует domain.VaultRepository и domain.BlobStorage поверх PostgreSQL.
type VaultRepo struct {
	pool *pgxpool.Pool
}

// NewVaultRepo создаёт экземпляр репозитория секретов и бинарных объектов.
func NewVaultRepo(pool *pgxpool.Pool) *VaultRepo {
	return &VaultRepo{pool: pool}
}

// Sync атомарно применяет входящие изменения клиента в транзакции, выявляет конфликты версий
// и возвращает все записи пользователя с версией строго больше lastKnownVersion.
func (r *VaultRepo) Sync(
	ctx context.Context,
	userID uuid.UUID,
	lastKnownVersion int64,
	changes []domain.EncryptedItem,
) (domain.SyncResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return domain.SyncResult{}, fmt.Errorf("begin sync tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var maxVer int64
	if verErr := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM vault_items WHERE user_id = $1`, userID).Scan(&maxVer); verErr != nil {
		return domain.SyncResult{}, fmt.Errorf("select max version: %w", verErr)
	}

	var conflicts []domain.EncryptedItem

	for _, item := range changes {
		var existing domain.EncryptedItem
		qErr := tx.QueryRow(ctx, `
			SELECT id, user_id, item_type, title_encrypted, payload_encrypted, meta_encrypted, version, revision, is_deleted, updated_at
			FROM vault_items
			WHERE id = $1 AND user_id = $2
			FOR UPDATE;
		`, item.ID, userID).Scan(
			&existing.ID,
			&existing.UserID,
			&existing.Type,
			&existing.TitleEncrypted,
			&existing.PayloadEncrypted,
			&existing.MetaEncrypted,
			&existing.Version,
			&existing.Revision,
			&existing.IsDeleted,
			&existing.UpdatedAt,
		)

		if qErr != nil && !errors.Is(qErr, pgx.ErrNoRows) {
			return domain.SyncResult{}, fmt.Errorf("lock vault item %s: %w", item.ID, qErr)
		}

		if qErr == nil && existing.Version > item.Version {
			conflicts = append(conflicts, existing)
			continue
		}

		maxVer++
		if errors.Is(qErr, pgx.ErrNoRows) {
			_, err = tx.Exec(ctx, `
				INSERT INTO vault_items (id, user_id, item_type, title_encrypted, payload_encrypted, meta_encrypted, version, revision, is_deleted, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, GREATEST(1, $8), $9, NOW());
			`, item.ID, userID, item.Type, item.TitleEncrypted, item.PayloadEncrypted, item.MetaEncrypted, maxVer, item.Revision, item.IsDeleted)
		} else {
			_, err = tx.Exec(ctx, `
				UPDATE vault_items
				SET item_type = $1,
				    title_encrypted = $2,
				    payload_encrypted = $3,
				    meta_encrypted = $4,
				    version = $5,
				    revision = GREATEST(vault_items.revision + 1, $6),
				    is_deleted = $7,
				    updated_at = NOW()
				WHERE id = $8 AND user_id = $9;
			`, item.Type, item.TitleEncrypted, item.PayloadEncrypted, item.MetaEncrypted, maxVer, item.Revision, item.IsDeleted, item.ID, userID)
		}
		if err != nil {
			return domain.SyncResult{}, fmt.Errorf("upsert vault item %s: %w", item.ID, err)
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT id, user_id, item_type, title_encrypted, payload_encrypted, meta_encrypted, version, revision, is_deleted, updated_at
		FROM vault_items
		WHERE user_id = $1 AND version > $2
		ORDER BY version ASC;
	`, userID, lastKnownVersion)
	if err != nil {
		return domain.SyncResult{}, fmt.Errorf("query updated vault items: %w", err)
	}
	defer rows.Close()

	var updates []domain.EncryptedItem
	for rows.Next() {
		var u domain.EncryptedItem
		if err := rows.Scan(
			&u.ID,
			&u.UserID,
			&u.Type,
			&u.TitleEncrypted,
			&u.PayloadEncrypted,
			&u.MetaEncrypted,
			&u.Version,
			&u.Revision,
			&u.IsDeleted,
			&u.UpdatedAt,
		); err != nil {
			return domain.SyncResult{}, fmt.Errorf("scan vault item: %w", err)
		}
		updates = append(updates, u)
	}
	if err := rows.Err(); err != nil {
		return domain.SyncResult{}, fmt.Errorf("iterate vault items: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.SyncResult{}, fmt.Errorf("commit sync tx: %w", err)
	}

	return domain.SyncResult{
		CurrentServerVersion: maxVer,
		Updates:              updates,
		Conflicts:            conflicts,
	}, nil
}

// VerifyOwnership проверяет принадлежность записи пользователю.
func (r *VaultRepo) VerifyOwnership(ctx context.Context, userID, itemID uuid.UUID) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vault_items WHERE id = $1 AND user_id = $2 AND is_deleted = FALSE);
	`, itemID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("verify ownership: %w", err)
	}
	return exists, nil
}

// Save сохраняет или обновляет зашифрованные бинарные данные в таблице vault_blobs.
func (r *VaultRepo) Save(ctx context.Context, info domain.BlobInfo, data []byte) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO vault_blobs (item_id, checksum_sha256, size_bytes, data)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (item_id) DO UPDATE
		SET checksum_sha256 = EXCLUDED.checksum_sha256,
		    size_bytes = EXCLUDED.size_bytes,
		    data = EXCLUDED.data;
	`, info.ItemID, info.ChecksumSHA256, info.SizeBytes, data)
	if err != nil {
		return fmt.Errorf("save vault blob: %w", err)
	}
	return nil
}

// Load извлекает метаданные и зашифрованный массив байт бинарного объекта.
func (r *VaultRepo) Load(ctx context.Context, itemID uuid.UUID) (domain.BlobInfo, []byte, error) {
	var (
		info domain.BlobInfo
		data []byte
	)
	err := r.pool.QueryRow(ctx, `
		SELECT item_id, checksum_sha256, size_bytes, data
		FROM vault_blobs
		WHERE item_id = $1;
	`, itemID).Scan(&info.ItemID, &info.ChecksumSHA256, &info.SizeBytes, &data)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.BlobInfo{}, nil, domain.ErrItemNotFound
		}
		return domain.BlobInfo{}, nil, fmt.Errorf("load vault blob: %w", err)
	}
	return info, data, nil
}
