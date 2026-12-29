// Package httpserver реализует HTTP-шлюз (grpc-gateway) и раздачу Swagger-документации.
package httpserver

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"github.com/ioncode/gophkeeper/api/openapi"
	"github.com/ioncode/httpcodec"
	"github.com/ioncode/ulog/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

const swaggerUIHTML = `<!DOCTYPE html>
<html lang="ru">
<head>
  <meta charset="UTF-8">
  <title>GophKeeper API — Swagger UI</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = () => {
      SwaggerUIBundle({ url: '/swagger/doc.json', dom_id: '#swagger-ui' });
    };
  </script>
</body>
</html>`

// NewGatewayHandler собирает HTTP-роутер с grpc-gateway, Swagger UI и middleware из ulog/httpcodec.
func NewGatewayHandler(ctx context.Context, grpcTarget string, enableTLS bool, log ulog.Logger) (http.Handler, error) {
	var dialCreds credentials.TransportCredentials
	if enableTLS {
		dialCreds = credentials.NewTLS(&tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13}) //nolint:gosec // loopback proxy to local grpc server
	} else {
		dialCreds = insecure.NewCredentials()
	}

	dialOpts := []grpc.DialOption{grpc.WithTransportCredentials(dialCreds)}
	gwMux := runtime.NewServeMux()

	if err := pb.RegisterAuthServiceHandlerFromEndpoint(ctx, gwMux, grpcTarget, dialOpts); err != nil {
		return nil, fmt.Errorf("register auth gateway handler: %w", err)
	}
	if err := pb.RegisterVaultServiceHandlerFromEndpoint(ctx, gwMux, grpcTarget, dialOpts); err != nil {
		return nil, fmt.Errorf("register vault gateway handler: %w", err)
	}

	codec := httpcodec.New(8192)
	r := chi.NewRouter()
	r.Use(
		ulog.TraceIDMiddleware,
		ulog.RecoveryMiddleware(log),
		ulog.LoggingMiddleware(log),
		codec.Middleware(),
	)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		codec.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Get("/swagger/doc.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(openapi.SwaggerSpec)
	})

	r.Get("/swagger", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger/", http.StatusMovedPermanently)
	})
	r.Get("/swagger/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(swaggerUIHTML))
	})

	r.Mount("/", gwMux)

	return r, nil
}
