package grpcserver

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// TokenValidator проверяет JWT-токен и возвращает ID пользователя.
type TokenValidator interface {
	ParseToken(tokenString string) (uuid.UUID, error)
}

func authenticateMetadata(ctx context.Context, validator TokenValidator) (uuid.UUID, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return uuid.Nil, status.Error(codes.Unauthenticated, "missing metadata")
	}

	vals := md.Get("authorization")
	if len(vals) == 0 {
		return uuid.Nil, status.Error(codes.Unauthenticated, "missing authorization token")
	}

	token := strings.TrimSpace(strings.TrimPrefix(vals[0], "Bearer"))
	uid, err := validator.ParseToken(token)
	if err != nil {
		return uuid.Nil, status.Error(codes.Unauthenticated, "invalid token")
	}

	return uid, nil
}
