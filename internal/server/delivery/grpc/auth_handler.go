package grpcserver

import (
	"context"
	"errors"

	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/ioncode/gophkeeper/internal/server/usecase"
	"github.com/ioncode/ulog/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// AuthUsecase определяет интерфейс бизнес-логики аутентификации.
type AuthUsecase interface {
	GetSalt(ctx context.Context, login string) ([]byte, error)
	Register(ctx context.Context, login string, authKey, kdfSalt []byte) (usecase.AuthToken, error)
	Login(ctx context.Context, login string, authKey []byte) (usecase.AuthToken, error)
}

// AuthHandler реализует gRPC-сервис pb.AuthServiceServer.
type AuthHandler struct {
	pb.UnimplementedAuthServiceServer
	auth AuthUsecase
	log  ulog.Logger
}

// NewAuthHandler создаёт экземпляр gRPC-обработчика аутентификации.
func NewAuthHandler(auth AuthUsecase, log ulog.Logger) *AuthHandler {
	return &AuthHandler{auth: auth, log: log}
}

// GetSalt возвращает криптографическую соль пользователя для KDF.
func (h *AuthHandler) GetSalt(ctx context.Context, req *pb.GetSaltRequest) (*pb.GetSaltResponse, error) {
	salt, err := h.auth.GetSalt(ctx, req.GetLogin())
	if err != nil {
		return nil, mapAuthError(err, h.log)
	}
	return &pb.GetSaltResponse{KdfSalt: salt}, nil
}

// Register регистрирует нового пользователя и возвращает JWT-токен.
func (h *AuthHandler) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.AuthResponse, error) {
	tok, err := h.auth.Register(ctx, req.GetLogin(), req.GetAuthKey(), req.GetKdfSalt())
	if err != nil {
		return nil, mapAuthError(err, h.log)
	}
	return &pb.AuthResponse{
		AccessToken: tok.AccessToken,
		ExpiresAt:   timestamppb.New(tok.ExpiresAt),
	}, nil
}

// Login аутентифицирует пользователя и возвращает JWT-токен.
func (h *AuthHandler) Login(ctx context.Context, req *pb.LoginRequest) (*pb.AuthResponse, error) {
	tok, err := h.auth.Login(ctx, req.GetLogin(), req.GetAuthKey())
	if err != nil {
		return nil, mapAuthError(err, h.log)
	}
	return &pb.AuthResponse{
		AccessToken: tok.AccessToken,
		ExpiresAt:   timestamppb.New(tok.ExpiresAt),
	}, nil
}

func mapAuthError(err error, log ulog.Logger) error {
	switch {
	case errors.Is(err, domain.ErrUserAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrInvalidCredentials):
		return status.Error(codes.Unauthenticated, err.Error())
	default:
		log.Error("auth rpc internal error", err)
		return status.Error(codes.Internal, "internal server error")
	}
}
