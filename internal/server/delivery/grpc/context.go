// Package grpcserver реализует бинарный gRPC-транспорт и перехватчики авторизации сервера GophKeeper.
package grpcserver

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey uint8

const userIDKey ctxKey = 1

// ContextWithUserID помещает идентификатор авторизованного пользователя в контекст.
func ContextWithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// UserIDFromContext извлекает идентификатор пользователя из контекста запроса.
func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	uid, ok := ctx.Value(userIDKey).(uuid.UUID)
	return uid, ok && uid != uuid.Nil
}
