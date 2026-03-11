package config

import pkgconfig "github.com/Skotchmaster/online_shop/pkg/config"

type Config struct {
	ServiceName     string
	ServerPort      int
	DatabaseURL     string
	AuthGRPCAddr    string
	CatalogGRPCAddr string
	JWTSecret       []byte
}

func Load() *Config {
	cfg := &Config{
		ServiceName:     pkgconfig.EnvDefault("SERVICE_NAME", "order"),
		ServerPort:      pkgconfig.EnvIntDefault("SERVER_PORT", 8080),
		DatabaseURL:     pkgconfig.EnvDefault("DATABASE_URL", ""),
		AuthGRPCAddr:    pkgconfig.EnvDefault("AUTH_GRPC_ADDR", ""),
		CatalogGRPCAddr: pkgconfig.EnvDefault("CATALOG_GRPC_ADDR", ""),
		JWTSecret:       []byte(pkgconfig.EnvDefault("JWT_SECRET", "")),
	}

	pkgconfig.MustNonEmpty(cfg.DatabaseURL, "DATABASE_URL")
	pkgconfig.MustNonEmpty(cfg.AuthGRPCAddr, "AUTH_GRPC_ADDR")
	pkgconfig.MustNonEmpty(cfg.CatalogGRPCAddr, "CATALOG_GRPC_ADDR")
	pkgconfig.MustNonEmptyBytes(cfg.JWTSecret, "JWT_SECRET")

	return cfg
}
