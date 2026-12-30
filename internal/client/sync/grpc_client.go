// Package syncclient реализует gRPC-клиент и двустороннюю синхронизацию хранилища GophKeeper.
package syncclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"time"

	pb "github.com/ioncode/gophkeeper/api/gen/go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

const (
	// DefaultRPCTimeout задаёт стандартный таймаут сетевых вызовов клиента.
	DefaultRPCTimeout = 15 * time.Second
	// BlobChunkSize определяет размер одного чанка при потоковой передаче бинарных файлов.
	BlobChunkSize = 64 * 1024
)

// GRPCClient инкапсулирует соединение и вызовы к серверу GophKeeper.
type GRPCClient struct {
	conn  *grpc.ClientConn
	auth  pb.AuthServiceClient
	vault pb.VaultServiceClient
}

// NewGRPCClient устанавливает gRPC-соединение с сервером.
// По умолчанию используется TLS 1.3 с проверкой сертификата сервера (через системный пул или caCertPath).
func NewGRPCClient(serverAddr string, enableTLS, skipTLSVerify bool, caCertPath string) (*GRPCClient, error) {
	var creds credentials.TransportCredentials
	if enableTLS {
		tlsCfg := &tls.Config{
			InsecureSkipVerify: skipTLSVerify, //nolint:gosec // controlled via explicit insecure-tls flag for local debugging
			MinVersion:         tls.VersionTLS13,
		}
		if skipTLSVerify {
			fmt.Fprintln(os.Stderr, "ПРЕДУПРЕЖДЕНИЕ: проверка TLS-сертификата сервера отключена (--insecure-tls). Используйте только для локальной отладки.")
		}
		if caCertPath != "" {
			pemData, err := os.ReadFile(caCertPath)
			if err != nil {
				return nil, fmt.Errorf("read ca certificate %s: %w", caCertPath, err)
			}
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pemData) {
				return nil, fmt.Errorf("failed to parse PEM certificate from %s", caCertPath)
			}
			tlsCfg.RootCAs = pool
		}
		creds = credentials.NewTLS(tlsCfg)
	} else {
		fmt.Fprintln(os.Stderr, "ПРЕДУПРЕЖДЕНИЕ: TLS-шифрование отключено (--tls=false). Трафик передаётся в открытом виде, используйте только для локальной отладки.")
		creds = insecure.NewCredentials()
	}

	conn, err := grpc.NewClient(serverAddr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("create grpc client: %w", err)
	}

	return &GRPCClient{
		conn:  conn,
		auth:  pb.NewAuthServiceClient(conn),
		vault: pb.NewVaultServiceClient(conn),
	}, nil
}

// Close закрывает gRPC-соединение.
func (c *GRPCClient) Close() error {
	return c.conn.Close()
}

// GetSalt запрашивает криптографическую соль пользователя с сервера.
func (c *GRPCClient) GetSalt(ctx context.Context, login string) ([]byte, error) {
	resp, err := c.auth.GetSalt(ctx, pb.GetSaltRequest_builder{Login: login}.Build())
	if err != nil {
		return nil, fmt.Errorf("rpc get salt: %w", err)
	}
	return resp.GetKdfSalt(), nil
}

// Register регистрирует нового пользователя на сервере и возвращает JWT-токен.
func (c *GRPCClient) Register(ctx context.Context, login string, authKey, kdfSalt []byte) (string, error) {
	resp, err := c.auth.Register(ctx, pb.RegisterRequest_builder{
		Login:   login,
		AuthKey: authKey,
		KdfSalt: kdfSalt,
	}.Build())
	if err != nil {
		return "", fmt.Errorf("rpc register: %w", err)
	}
	return resp.GetAccessToken(), nil
}

// Login выполняет аутентификацию и возвращает JWT-токен.
func (c *GRPCClient) Login(ctx context.Context, login string, authKey []byte) (string, error) {
	resp, err := c.auth.Login(ctx, pb.LoginRequest_builder{
		Login:   login,
		AuthKey: authKey,
	}.Build())
	if err != nil {
		return "", fmt.Errorf("rpc login: %w", err)
	}
	return resp.GetAccessToken(), nil
}

func withAuthToken(ctx context.Context, token string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
}
