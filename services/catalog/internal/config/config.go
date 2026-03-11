package config

import pkgconfig "github.com/Skotchmaster/online_shop/pkg/config"

type Config struct {
	ServiceName         string
	ServerPort          int
	DatabaseURL         string
	AuthGRPCAddr        string
	CatalogGRPCBindAddr string
	JWTSecret           []byte
}

func Load() *Config {
	cfg := &Config{
		ServiceName:         pkgconfig.EnvDefault("SERVICE_NAME", "catalog"),
		ServerPort:          pkgconfig.EnvIntDefault("SERVER_PORT", 8080),
		DatabaseURL:         pkgconfig.EnvDefault("DATABASE_URL", ""),
		AuthGRPCAddr:        pkgconfig.EnvDefault("AUTH_GRPC_ADDR", ""),
		CatalogGRPCBindAddr: pkgconfig.EnvDefault("CATALOG_GRPC_BIND_ADDR", ":9091"),
		JWTSecret:           []byte(pkgconfig.EnvDefault("JWT_SECRET", "")),
	}

	pkgconfig.MustNonEmpty(cfg.DatabaseURL, "DATABASE_URL")
	pkgconfig.MustNonEmpty(cfg.AuthGRPCAddr, "AUTH_GRPC_ADDR")
	pkgconfig.MustNonEmpty(cfg.CatalogGRPCBindAddr, "CATALOG_GRPC_BIND_ADDR")
	pkgconfig.MustNonEmptyBytes(cfg.JWTSecret, "JWT_SECRET")

	return cfg
}
