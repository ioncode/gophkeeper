// Package cli реализует командный интерфейс (Cobra) и запуск TUI клиента GophKeeper.
package cli

import (
	"context"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ioncode/gophkeeper/internal/client/config"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/client/ui/tui"
	"github.com/spf13/cobra"
)

// BuildInfo содержит метаданные сборки бинарника клиента, передаваемые через -ldflags.
type BuildInfo struct {
	Version string
	Date    string
	Commit  string
}

type appDeps struct {
	cfg    config.ClientConfig
	store  *storage.BoltStore
	client *syncclient.GRPCClient
	mgr    *syncclient.VaultManager
}

// NewRootCmd собирает дерево CLI-команд клиента с запуском TUI по умолчанию.
func NewRootCmd(build BuildInfo) *cobra.Command {
	cfg := config.LoadFromEnv()
	deps := &appDeps{cfg: cfg}

	rootCmd := &cobra.Command{
		Use:   "gophkeeper",
		Short: "GophKeeper — защищённый менеджер паролей и приватных данных",
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Name() == "version" || cmd.Name() == "help" {
				return nil
			}
			store, err := storage.Open(deps.cfg.DBPath)
			if err != nil {
				return err
			}
			client, err := syncclient.NewGRPCClient(deps.cfg.ServerAddr, deps.cfg.EnableTLS, deps.cfg.SkipTLSVerify, deps.cfg.TLSCACert)
			if err != nil {
				_ = store.Close()
				return err
			}
			deps.store = store
			deps.client = client
			deps.mgr = syncclient.NewVaultManager(store, client)
			return nil
		},
		PersistentPostRun: func(_ *cobra.Command, _ []string) {
			if deps.client != nil {
				_ = deps.client.Close()
			}
			if deps.store != nil {
				_ = deps.store.Close()
			}
		},
		RunE: func(_ *cobra.Command, _ []string) error {
			_, err := deps.store.LoadSession()
			hasSession := err == nil
			p := tea.NewProgram(tui.NewModel(deps.mgr, hasSession), tea.WithAltScreen())
			_, runErr := p.Run()
			return runErr
		},
	}

	rootCmd.PersistentFlags().StringVar(&deps.cfg.ServerAddr, "server", cfg.ServerAddr, "Адрес gRPC-сервера")
	rootCmd.PersistentFlags().StringVar(&deps.cfg.DBPath, "db", cfg.DBPath, "Путь к локальной базе секретов")
	rootCmd.PersistentFlags().BoolVar(&deps.cfg.EnableTLS, "tls", cfg.EnableTLS, "Использовать TLS-соединение")
	rootCmd.PersistentFlags().BoolVar(&deps.cfg.SkipTLSVerify, "insecure-tls", cfg.SkipTLSVerify, "Отключить проверку TLS-сертификата (только для отладки)")
	rootCmd.PersistentFlags().StringVar(&deps.cfg.TLSCACert, "ca-cert", cfg.TLSCACert, "Путь к корневому/самоподписанному CA-сертификату сервера (PEM)")

	rootCmd.AddCommand(
		newVersionCmd(build),
		newRegisterCmd(deps),
		newLoginCmd(deps),
		newSyncCmd(deps),
		newListCmd(deps),
		newAddFileCmd(deps),
		newGetFileCmd(deps),
		newOTPCmd(deps),
	)

	return rootCmd
}

func newVersionCmd(build BuildInfo) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Вывести версию и дату сборки клиента",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Fprintf(os.Stdout, "GophKeeper Client\nVersion: %s\nBuild Date: %s\nCommit: %s\n",
				build.Version, build.Date, build.Commit)
		},
	}
}

func newRegisterCmd(deps *appDeps) *cobra.Command {
	var login, password string
	cmd := &cobra.Command{
		Use:   "register",
		Short: "Зарегистрировать нового пользователя",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
			defer cancel()
			if err := deps.mgr.Register(ctx, login, password); err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, "Регистрация выполнена успешно.")
			return nil
		},
	}
	cmd.Flags().StringVarP(&login, "login", "l", "", "Логин пользователя")
	cmd.Flags().StringVarP(&password, "password", "p", "", "Мастер-пароль")
	_ = cmd.MarkFlagRequired("login")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

func newLoginCmd(deps *appDeps) *cobra.Command {
	var login, password string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Выполнить вход и синхронизировать хранилище",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
			defer cancel()
			if err := deps.mgr.Login(ctx, login, password); err != nil {
				return err
			}
			conflicts, err := deps.mgr.Sync(ctx)
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "Вход выполнен. Синхронизация завершена (конфликтов: %d).\n", conflicts)
			return nil
		},
	}
	cmd.Flags().StringVarP(&login, "login", "l", "", "Логин пользователя")
	cmd.Flags().StringVarP(&password, "password", "p", "", "Мастер-пароль")
	_ = cmd.MarkFlagRequired("login")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

func newSyncCmd(deps *appDeps) *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "Синхронизировать локальные изменения с сервером",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
			defer cancel()
			conflicts, err := deps.mgr.Sync(ctx)
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "Синхронизация завершена (конфликтов: %d).\n", conflicts)
			return nil
		},
	}
}
