package config

import "github.com/Skotchmaster/online_shop/pkg/config"

type ServiceConfig struct {
	config.Config
}

func Load() ServiceConfig {
	cfg := config.Load()

	config.MustNonEmpty(cfg.DatabaseURL, "DATABASE_URL")
	config.MustNonEmptyBytes(cfg.JWTAccessSecret, "JWT_SECRET")
	config.MustNonEmpty(cfg.AuthGRPCAddr, "AUTH_GRPC_ADDR")
	config.MustNonEmpty(cfg.CatalogGRPCBindAddr, "CATALOG_GRPC_BIND_ADDR")

	return ServiceConfig{Config: cfg}
}
