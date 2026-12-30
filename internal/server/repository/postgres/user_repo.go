package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserRepo реализует domain.UserRepository поверх PostgreSQL.
type UserRepo struct {
	pool *pgxpool.Pool
}

// NewUserRepo создаёт экземпляр репозитория пользователей.
func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

// Create регистрирует нового пользователя в таблице users.
func (r *UserRepo) Create(ctx context.Context, user domain.User) (domain.User, error) {
	query := `
INSERT INTO users (login, auth_hash, kdf_salt)
VALUES ($1, $2, $3)
RETURNING id, created_at;
`

	err := r.pool.QueryRow(ctx, query, user.Login, user.AuthHash, user.KDFSalt).
		Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.User{}, domain.ErrUserAlreadyExists
		}
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

// GetByLogin возвращает пользователя по его уникальному логину.
func (r *UserRepo) GetByLogin(ctx context.Context, login string) (domain.User, error) {
	query := `
SELECT id, login, auth_hash, kdf_salt, created_at
FROM users
WHERE login = $1;
`

	var u domain.User
	err := r.pool.QueryRow(ctx, query, login).
		Scan(&u.ID, &u.Login, &u.AuthHash, &u.KDFSalt, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, domain.ErrInvalidCredentials
		}
		return domain.User{}, fmt.Errorf("get user by login: %w", err)
	}

	return u, nil
}
