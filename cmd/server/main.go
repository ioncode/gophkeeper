// Package main содержит точку входа серверного приложения GophKeeper.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ioncode/gophkeeper/internal/server/config"
	grpcserver "github.com/ioncode/gophkeeper/internal/server/delivery/grpc"
	httpserver "github.com/ioncode/gophkeeper/internal/server/delivery/http"
	"github.com/ioncode/gophkeeper/internal/server/repository/postgres"
	"github.com/ioncode/gophkeeper/internal/server/usecase"
	"github.com/ioncode/gophkeeper/internal/tlsutil"
	"github.com/ioncode/ulog/v3"
	"github.com/ioncode/ulog/v3/adapters/uzerolog"
	"github.com/rs/zerolog"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
)

var (
	buildVersion = "N/A"
	buildDate    = "N/A"
	buildCommit  = "N/A"
)

func main() {
	nativeLog := zerolog.New(os.Stdout).With().Timestamp().Logger()
	log := uzerolog.NewZerologAdapter(nativeLog)

	if err := run(log); err != nil {
		log.Error("server stopped with error", err)
		os.Exit(1)
	}
}

func run(log ulog.Logger) error {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		return err
	}

	log.Info("starting gophkeeper server",
		ulog.String("version", buildVersion),
		ulog.String("build_date", buildDate),
		ulog.String("commit", buildCommit),
		ulog.String("grpc_addr", cfg.GRPCAddr),
		ulog.String("http_addr", cfg.HTTPAddr),
		ulog.Bool("tls", cfg.EnableTLS),
	)

	if migErr := postgres.RunMigrations(cfg.DatabaseDSN); migErr != nil {
		return fmt.Errorf("run db migrations: %w", migErr)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	pool, err := postgres.NewPool(rootCtx, cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	userRepo := postgres.NewUserRepo(pool)
	vaultRepo := postgres.NewVaultRepo(pool)

	authUC := usecase.NewAuthService(userRepo, cfg.JWTSecret, cfg.TokenTTL)
	vaultUC := usecase.NewVaultService(vaultRepo, vaultRepo, cfg.MaxBlobBytes())

	var tlsCfg *tls.Config
	if cfg.EnableTLS {
		tlsCfg, err = tlsutil.LoadOrGenerateConfig(cfg.TLSCertPath, cfg.TLSKeyPath, cfg.GRPCAddr, cfg.HTTPAddr)
		if err != nil {
			return fmt.Errorf("configure tls: %w", err)
		}
	}

	grpcLis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen grpc %s: %w", cfg.GRPCAddr, err)
	}
	httpLis, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		_ = grpcLis.Close()
		return fmt.Errorf("listen http %s: %w", cfg.HTTPAddr, err)
	}

	grpcSrv := grpcserver.NewServer(authUC, vaultUC, authUC, cfg.MaxBlobBytes(), tlsCfg, log)
	gwHandler, err := httpserver.NewGatewayHandler(rootCtx, grpcLis.Addr().String(), cfg.EnableTLS, log)
	if err != nil {
		_ = grpcLis.Close()
		_ = httpLis.Close()
		return err
	}

	httpSrv := &http.Server{
		Handler:           gwHandler,
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 5 * time.Second,
	}

	eg, gCtx := errgroup.WithContext(rootCtx)

	eg.Go(func() error {
		log.Info("grpc server listening", ulog.String("addr", grpcLis.Addr().String()))
		if err := grpcSrv.Serve(grpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("grpc serve: %w", err)
		}
		return nil
	})

	eg.Go(func() error {
		log.Info("http/swagger gateway listening", ulog.String("addr", httpLis.Addr().String()))
		var srvErr error
		if cfg.EnableTLS {
			srvErr = httpSrv.ServeTLS(httpLis, "", "")
		} else {
			srvErr = httpSrv.Serve(httpLis)
		}
		if srvErr != nil && !errors.Is(srvErr, http.ErrServerClosed) {
			return fmt.Errorf("http serve: %w", srvErr)
		}
		return nil
	})

	eg.Go(func() error {
		<-gCtx.Done()
		log.Info("shutting down servers gracefully")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		wg.Go(func() {
			_ = httpSrv.Shutdown(shutdownCtx)
		})

		grpcDone := make(chan struct{})
		go func() {
			grpcSrv.GracefulStop()
			close(grpcDone)
		}()

		wg.Go(func() {
			select {
			case <-grpcDone:
			case <-shutdownCtx.Done():
				grpcSrv.Stop()
				<-grpcDone
			}
		})

		wg.Wait()
		return nil
	})

	if err := eg.Wait(); err != nil {
		return err
	}

	log.Info("gophkeeper server stopped cleanly")
	return nil
}
