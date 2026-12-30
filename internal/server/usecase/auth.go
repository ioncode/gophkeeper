// Package usecase реализует бизнес-логику серверной части GophKeeper.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

const (
	minLoginLen = 3
	maxLoginLen = 64
	minSaltLen  = 16
)

// AuthToken представляет выпущенный сессионный токен доступа.
type AuthToken struct {
	AccessToken string
	ExpiresAt   time.Time
}

// AuthService управляет регистрацией, входом пользователей и проверкой JWT-токенов.
type AuthService struct {
	users     domain.UserRepository
	jwtSecret []byte
	tokenTTL  time.Duration
}

// NewAuthService создаёт экземпляр сервиса аутентификации.
func NewAuthService(users domain.UserRepository, jwtSecret string, tokenTTL time.Duration) *AuthService {
	return &AuthService{
		users:     users,
		jwtSecret: []byte(jwtSecret),
		tokenTTL:  tokenTTL,
	}
}

// GetSalt возвращает криптографическую соль пользователя для KDF на стороне клиента.
func (s *AuthService) GetSalt(ctx context.Context, login string) ([]byte, error) {
	login = strings.TrimSpace(login)
	if login == "" {
		return nil, domain.ErrInvalidCredentials
	}
	user, err := s.users.GetByLogin(ctx, login)
	if err != nil {
		return nil, err
	}
	return user.KDFSalt, nil
}

// Register регистрирует нового пользователя с клиентским производным ключом authKey.
func (s *AuthService) Register(ctx context.Context, login string, authKey, kdfSalt []byte) (AuthToken, error) {
	login = strings.TrimSpace(login)
	if len(login) < minLoginLen || len(login) > maxLoginLen || len(authKey) == 0 || len(kdfSalt) < minSaltLen {
		return AuthToken{}, domain.ErrInvalidCredentials
	}

	hash, err := bcrypt.GenerateFromPassword(authKey, bcrypt.DefaultCost)
	if err != nil {
		return AuthToken{}, fmt.Errorf("hash auth key: %w", err)
	}

	user, err := s.users.Create(ctx, domain.User{
		Login:    login,
		AuthHash: string(hash),
		KDFSalt:  kdfSalt,
	})
	if err != nil {
		return AuthToken{}, err
	}

	return s.issueToken(user.ID)
}

// Login проверяет ключ аутентификации пользователя и выдаёт JWT-токен.
func (s *AuthService) Login(ctx context.Context, login string, authKey []byte) (AuthToken, error) {
	login = strings.TrimSpace(login)
	if login == "" || len(authKey) == 0 {
		return AuthToken{}, domain.ErrInvalidCredentials
	}

	user, err := s.users.GetByLogin(ctx, login)
	if err != nil {
		return AuthToken{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.AuthHash), authKey); err != nil {
		return AuthToken{}, domain.ErrInvalidCredentials
	}

	return s.issueToken(user.ID)
}

// ParseToken валидирует JWT-токен и извлекает идентификатор пользователя.
func (s *AuthService) ParseToken(tokenString string) (uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return uuid.Nil, errors.New("invalid or expired token")
	}

	claims, ok := token.Claims.(*jwt.RegisteredClaims)
	if !ok || claims.Subject == "" {
		return uuid.Nil, errors.New("missing subject in token")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid user id in token: %w", err)
	}

	return userID, nil
}

func (s *AuthService) issueToken(userID uuid.UUID) (AuthToken, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(s.tokenTTL)

	claims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return AuthToken{}, fmt.Errorf("sign jwt token: %w", err)
	}

	return AuthToken{
		AccessToken: signed,
		ExpiresAt:   expiresAt,
	}, nil
}
