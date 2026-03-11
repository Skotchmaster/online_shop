package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Skotchmaster/online_shop/pkg/authgrpc"
	pkgdb "github.com/Skotchmaster/online_shop/pkg/db"
	"github.com/Skotchmaster/online_shop/pkg/logging"
	loggingmw "github.com/Skotchmaster/online_shop/pkg/middleware/logging"
	"github.com/Skotchmaster/online_shop/services/auth/internal/config"
	"github.com/Skotchmaster/online_shop/services/auth/internal/grpcserver"
	"github.com/Skotchmaster/online_shop/services/auth/internal/httpserver"
	"github.com/Skotchmaster/online_shop/services/auth/internal/repo"
	"github.com/Skotchmaster/online_shop/services/auth/internal/service"
	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
	"google.golang.org/grpc"
)

func main() {
	cfg := config.Load()
	logger := logging.New(os.Getenv("LOG_LEVEL")).With("service", cfg.ServiceName)
	slog.SetDefault(logger)

	initCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := pkgdb.Open(initCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatalf("db init error: %v", err)
	}

	e := echo.New()
	e.Use(echomw.Recover())
	e.Use(echomw.RequestID())
	e.Use(loggingmw.RequestLogger(logger))
	e.Use(echomw.CORS())

	gormRepo := repo.GormRepo{
		DB:            db,
		JWTSecret:     cfg.JWTSecret,
		RefreshSecret: cfg.RefreshSecret,
	}

	authService := &service.AuthService{
		Repo: gormRepo,
	}

	authHandler := &httpserver.AuthHTTP{
		Svc: authService,
	}
	grpcHandler := &grpcserver.AuthInternal{Svc: authService}

	httpserver.Register(e, &httpserver.Deps{
		AuthHandler: authHandler,
		JWT_Secret:  cfg.JWTSecret,
	})

	lis, err := net.Listen("tcp", cfg.AuthGRPCBindAddr)
	if err != nil {
		log.Fatalf("grpc listen error: %v", err)
	}

	grpcSrv := grpc.NewServer()
	authgrpc.RegisterAuthInternalServer(grpcSrv, grpcHandler)

	httpSrv := &http.Server{
		Addr:              cfg.AuthURL,
		Handler:           e,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		ReadHeaderTimeout: 3 * time.Second,
	}

	go func() {
		logger.Info("http server listening", "addr", httpSrv.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http serve: %v", err)
		}
	}()

	go func() {
		if err := grpcSrv.Serve(lis); err != nil {
			log.Fatalf("grpc serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	logger.Info("shutting down auth service")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
	grpcSrv.GracefulStop()

	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}

	logger.Info("auth service stopped")
}
