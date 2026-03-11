package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Skotchmaster/online_shop/pkg/authgrpc"
	pkgdb "github.com/Skotchmaster/online_shop/pkg/db"
	"github.com/Skotchmaster/online_shop/pkg/logging"
	loggingmw "github.com/Skotchmaster/online_shop/pkg/middleware/logging"
	"github.com/Skotchmaster/online_shop/services/cart/internal/config"
	"github.com/Skotchmaster/online_shop/services/cart/internal/httpserver"
	"github.com/Skotchmaster/online_shop/services/cart/internal/repo"
	"github.com/Skotchmaster/online_shop/services/cart/internal/service"
	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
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

	Repo := &repo.GormRepo{
		DB: db,
	}

	cartService := &service.CartService{
		Repo: Repo,
	}

	cartHandler := &httpserver.CartHTTP{
		Svc: cartService,
	}

	authClient, err := authgrpc.NewClient(cfg.AuthGRPCAddr)
	if err != nil {
		log.Fatalf("auth grpc client init error: %v", err)
	}
	defer authClient.Close()

	httpserver.Register(e, &httpserver.Deps{
		CartHandler: cartHandler,
		JWTSecret:   cfg.JWTSecret,
		AuthClient:  authClient,
	})

	httpSrv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.ServerPort),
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

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	logger.Info("shutting down cart service")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}

	sqlDB, err := db.DB()
	if err == nil {
		_ = sqlDB.Close()
	}

	logger.Info("cart service stopped")
}
