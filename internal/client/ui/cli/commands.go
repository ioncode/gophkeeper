package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/ioncode/gophkeeper/internal/client/crypto"
	"github.com/ioncode/gophkeeper/internal/client/storage"
	syncclient "github.com/ioncode/gophkeeper/internal/client/sync"
	"github.com/ioncode/gophkeeper/internal/domain"
	"github.com/spf13/cobra"
)

func newAddFileCmd(deps *appDeps) *cobra.Command {
	var title, filePath, meta, password string
	cmd := &cobra.Command{
		Use:   "add-file",
		Short: "Зашифровать и сохранить произвольный бинарный файл",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := deps.mgr.Unlock(password); err != nil {
				return err
			}
			raw, err := os.ReadFile(filePath)
			if err != nil {
				return fmt.Errorf("read source file: %w", err)
			}
			id, err := deps.mgr.SaveBinary(uuid.Nil, title, raw, meta)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
			defer cancel()
			if _, err := deps.mgr.Sync(ctx); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "Файл сохранён и синхронизирован. ID: %s\n", id)
			return nil
		},
	}
	cmd.Flags().StringVarP(&title, "title", "t", "", "Название записи")
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "Путь к исходному файлу")
	cmd.Flags().StringVarP(&meta, "meta", "m", "", "Произвольная метаинформация")
	cmd.Flags().StringVarP(&password, "password", "p", "", "Мастер-пароль")
	_ = cmd.MarkFlagRequired("title")
	_ = cmd.MarkFlagRequired("file")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

func newGetFileCmd(deps *appDeps) *cobra.Command {
	var idStr, outPath, password string
	cmd := &cobra.Command{
		Use:   "get-file",
		Short: "Скачать и расшифровать бинарный файл на диск",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := deps.mgr.Unlock(password); err != nil {
				return err
			}
			id, err := uuid.Parse(idStr)
			if err != nil {
				return fmt.Errorf("invalid item uuid: %w", err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), syncclient.DefaultRPCTimeout)
			defer cancel()
			data, err := deps.mgr.GetDecryptedBinary(ctx, id)
			if err != nil {
				return err
			}
			if err := os.WriteFile(outPath, data, storage.DBFileMode); err != nil {
				return fmt.Errorf("write output file: %w", err)
			}
			fmt.Fprintf(os.Stdout, "Файл успешно расшифрован и сохранён в %s (%d байт)\n", outPath, len(data))
			return nil
		},
	}
	cmd.Flags().StringVar(&idStr, "id", "", "UUID бинарной записи")
	cmd.Flags().StringVarP(&outPath, "out", "o", "", "Путь для сохранения расшифрованного файла")
	cmd.Flags().StringVarP(&password, "password", "p", "", "Мастер-пароль")
	_ = cmd.MarkFlagRequired("id")
	_ = cmd.MarkFlagRequired("out")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

func newOTPCmd(deps *appDeps) *cobra.Command {
	var title, password string
	cmd := &cobra.Command{
		Use:   "otp",
		Short: "Сгенерировать текущий одноразовый пароль (TOTP) по названию записи",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := deps.mgr.Unlock(password); err != nil {
				return err
			}
			items, err := deps.mgr.ListDecrypted()
			if err != nil {
				return err
			}
			for _, item := range items {
				if item.Type == domain.ItemTypeOTP && strings.EqualFold(item.Title, title) {
					var cfg domain.OTPPayload
					if err := json.Unmarshal(item.Payload, &cfg); err != nil {
						return err
					}
					res, err := crypto.GenerateTOTP(cfg, time.Now())
					if err != nil {
						return err
					}
					fmt.Fprintf(os.Stdout, "OTP [%s]: %s (действует ещё %d сек.)\n", item.Title, res.Code, res.RemainingSeconds)
					return nil
				}
			}
			return domain.ErrItemNotFound
		},
	}
	cmd.Flags().StringVarP(&title, "title", "t", "", "Название OTP-записи")
	cmd.Flags().StringVarP(&password, "password", "p", "", "Мастер-пароль")
	_ = cmd.MarkFlagRequired("title")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}

func newListCmd(deps *appDeps) *cobra.Command {
	var password string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Вывести список всех сохранённых записей и их UUID",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := deps.mgr.Unlock(password); err != nil {
				return err
			}
			items, err := deps.mgr.ListDecrypted()
			if err != nil {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(os.Stdout, "Хранилище пусто.")
				return nil
			}
			for _, it := range items {
				fmt.Fprintf(os.Stdout, "[type=%d] %s | ID: %s | v%d\n", it.Type, it.Title, it.ID, it.Revision)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&password, "password", "p", "", "Мастер-пароль")
	_ = cmd.MarkFlagRequired("password")
	return cmd
}
