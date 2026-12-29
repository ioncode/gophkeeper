package grpcserver

import (
	"context"
	"time"

	"github.com/ioncode/ulog/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

type wrappedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

// Context возвращает контекст запроса с идентификатором пользователя.
func (w *wrappedServerStream) Context() context.Context {
	return w.ctx
}

// StreamAuthInterceptor проверяет JWT-токен для потоковых RPC (UploadBlob / DownloadBlob).
func StreamAuthInterceptor(validator TokenValidator, log ulog.Logger) grpc.StreamServerInterceptor {
	return func(
		srv any,
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		start := time.Now()

		uid, err := authenticateMetadata(ss.Context(), validator)
		if err != nil {
			return err
		}

		wrapped := &wrappedServerStream{
			ServerStream: ss,
			ctx:          ContextWithUserID(ss.Context(), uid),
		}

		err = handler(srv, wrapped)
		log.Info("grpc stream request",
			ulog.String("method", info.FullMethod),
			ulog.String("code", status.Code(err).String()),
			ulog.Int("duration_ms", int(time.Since(start).Milliseconds())),
		)
		return err
	}
}
