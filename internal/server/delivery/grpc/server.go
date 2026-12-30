package grpcserver

import (
	"crypto/tls"

	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/ulog/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// NewServer собирает сконфигурированный gRPC-сервер с перехватчиками авторизации и TLS.
func NewServer(
	authUC AuthUsecase,
	vaultUC VaultUsecase,
	validator TokenValidator,
	maxBlobBytes int64,
	tlsCfg *tls.Config,
	log ulog.Logger,
) *grpc.Server {
	opts := []grpc.ServerOption{
		grpc.UnaryInterceptor(UnaryAuthInterceptor(validator, log)),
		grpc.StreamInterceptor(StreamAuthInterceptor(validator, log)),
	}
	if tlsCfg != nil {
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsCfg)))
	}

	srv := grpc.NewServer(opts...)
	pb.RegisterAuthServiceServer(srv, NewAuthHandler(authUC, log))
	pb.RegisterVaultServiceServer(srv, NewVaultHandler(vaultUC, maxBlobBytes, log))

	return srv
}
