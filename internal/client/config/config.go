// Package config управляет конфигурацией CLI/TUI клиента GophKeeper.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultServerAddr = "localhost:3200"
	defaultAppDirName = ".gophkeeper"
	defaultDBFileName = "vault.db"
)

// ClientConfig описывает настройки подключения к серверу и локального кэша клиента.
type ClientConfig struct {
	ServerAddr    string
	DBPath        string
	EnableTLS     bool
	SkipTLSVerify bool
}

// DefaultDBPath возвращает стандартный путь к локальной базе секретов в домашней директории.
func DefaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return defaultDBFileName
	}
	return filepath.Join(home, defaultAppDirName, defaultDBFileName)
}

// LoadFromEnv считывает настройки клиента из переменных окружения с префиксом GK_.
func LoadFromEnv() ClientConfig {
	cfg := ClientConfig{
		ServerAddr:    defaultServerAddr,
		DBPath:        DefaultDBPath(),
		EnableTLS:     false,
		SkipTLSVerify: true,
	}

	if addr := strings.TrimSpace(os.Getenv("GK_SERVER_ADDR")); addr != "" {
		cfg.ServerAddr = addr
	}
	if db := strings.TrimSpace(os.Getenv("GK_DB_PATH")); db != "" {
		cfg.DBPath = db
	}
	if tlsVal := strings.TrimSpace(os.Getenv("GK_ENABLE_TLS")); tlsVal != "" {
		cfg.EnableTLS = strings.EqualFold(tlsVal, "true") || tlsVal == "1"
	}
	if skipVal := strings.TrimSpace(os.Getenv("GK_SKIP_TLS_VERIFY")); skipVal != "" {
		cfg.SkipTLSVerify = strings.EqualFold(skipVal, "true") || skipVal == "1"
	}

	return cfg
}
