package config

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type Config struct {
	AuthURL          string
	AuthGRPCBindAddr string
	JWTSecret        []byte
	RefreshSecret    []byte
}

func must(v string, name string) string {
	if v == "" {
		log.Fatalf("missing required env %s", name)
	}
	return v
}

func Load() *Config {
	cfg := &Config{
		AuthURL:          must(os.Getenv("AUTH_URL"), "AUTH_URL"),
		AuthGRPCBindAddr: defaultValue(os.Getenv("AUTH_GRPC_BIND_ADDR"), ":9090"),
		JWTSecret:        []byte(must(os.Getenv("JWT_SECRET"), "JWT_SECRET")),
		RefreshSecret:    []byte(must(os.Getenv("REFRESH_SECRET"), "REFRESH_SECRET")),
	}
	return cfg
}

func defaultValue(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func configurePool(sqlDB *sql.DB) {
	const (
		maxOpenConns    = 20
		maxIdleConns    = 10
		connMaxLifetime = 30 * time.Minute
		connMaxIdleTime = 5 * time.Minute
	)

	sqlDB.SetMaxOpenConns(maxOpenConns)
	sqlDB.SetMaxIdleConns(maxIdleConns)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)
	sqlDB.SetConnMaxIdleTime(connMaxIdleTime)
}

func InitDB(ctx context.Context) (*gorm.DB, error) {
	dsn := must(os.Getenv("DATABASE_URL"), "DATABASE_URL")

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		PrepareStmt: true,
		NowFunc:     func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("подключение к БД: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("получение sql.DB: %w", err)
	}
	configurePool(sqlDB)

	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return nil, fmt.Errorf("ping БД: %w", err)
	}

	return db, nil
}
