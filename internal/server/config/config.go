// Package config отвечает за загрузку и валидацию конфигурации сервера GophKeeper.
package config

import (
	"errors"
	"fmt"
	"time"

	"github.com/ioncode/confy"
)

// ServerConfig описывает параметры запуска сервера в соответствии с принципами 12-Factor App.
type ServerConfig struct {
	GRPCAddr      string        `flag:"grpc-addr" env:"GRPC_ADDR" default:":3200" usage:"Адрес и порт запуска gRPC-сервера"`
	HTTPAddr      string        `flag:"http-addr" env:"HTTP_ADDR" default:":8080" usage:"Адрес и порт запуска HTTP/Swagger шлюза"`
	DatabaseDSN   string        `flag:"d" env:"DATABASE_DSN" required:"true" usage:"DSN подключения к PostgreSQL"`
	JWTSecret     string        `flag:"jwt-secret" env:"JWT_SECRET" required:"true" usage:"Секретный ключ подписи JWT-токенов"`
	TokenTTL      time.Duration `flag:"token-ttl" env:"TOKEN_TTL" default:"24h" usage:"Время жизни токена доступа"`
	MaxBlobSizeMB int           `flag:"max-blob-mb" env:"MAX_BLOB_MB" default:"25" usage:"Максимальный размер бинарного файла в МБ"`
	EnableTLS     bool          `flag:"s" env:"ENABLE_TLS" default:"true" usage:"Включить TLS-шифрование"`
	TLSCertPath   string        `flag:"tls-cert" env:"TLS_CERT" default:"" usage:"Путь к файлу TLS-сертификата (пусто = автогенерация)"`
	TLSKeyPath    string        `flag:"tls-key" env:"TLS_KEY" default:"" usage:"Путь к файлу приватного ключа TLS"`
}

// Load считывает конфигурацию из дефолтов, флагов командной строки и переменных окружения с префиксом GK_.
func Load(args []string) (*ServerConfig, error) {
	var cfg ServerConfig
	loader := confy.New("GK_", args)
	if err := loader.Load(&cfg); err != nil {
		return nil, fmt.Errorf("load server config: %w", err)
	}
	return &cfg, nil
}

// Validate проверяет согласованность параметров конфигурации после загрузки confy.
func (c *ServerConfig) Validate() error {
	if c.MaxBlobSizeMB <= 0 || c.MaxBlobSizeMB > 100 {
		return errors.New("max-blob-mb должен быть в диапазоне от 1 до 100 МБ")
	}
	if (c.TLSCertPath == "") != (c.TLSKeyPath == "") {
		return errors.New("необходимо указать оба файла TLS (tls-cert и tls-key) или оставить оба пустыми")
	}
	return nil
}

// MaxBlobBytes возвращает лимит размера бинарного объекта в байтах.
func (c *ServerConfig) MaxBlobBytes() int64 {
	return int64(c.MaxBlobSizeMB) * 1024 * 1024
}
