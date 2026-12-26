package grpcserver

import (
	"context"
	"strings"
	"time"

	"github.com/ioncode/ulog/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// UnaryAuthInterceptor проверяет JWT-токен для защищённых методов и логирует вызовы через ulog.
func UnaryAuthInterceptor(validator TokenValidator, log ulog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		if !strings.HasPrefix(info.FullMethod, "/gophkeeper.v1.AuthService/") {
			uid, err := authenticateMetadata(ctx, validator)
			if err != nil {
				return nil, err
			}
			ctx = ContextWithUserID(ctx, uid)
		}

		resp, err := handler(ctx, req)
		log.Info("grpc unary request",
			ulog.String("method", info.FullMethod),
			ulog.String("code", status.Code(err).String()),
			ulog.Int("duration_ms", int(time.Since(start).Milliseconds())),
		)
		return resp, err
	}
}
