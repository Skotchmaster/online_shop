package config

import pkgconfig "github.com/Skotchmaster/online_shop/pkg/config"

type Config struct {
	ServiceName      string
	ServerPort       int
	DatabaseURL      string
	AuthURL          string
	AuthGRPCBindAddr string
	JWTSecret        []byte
	RefreshSecret    []byte
}

func Load() *Config {
	cfg := &Config{
		ServiceName:      pkgconfig.EnvDefault("SERVICE_NAME", "auth"),
		ServerPort:       pkgconfig.EnvIntDefault("SERVER_PORT", 8080),
		DatabaseURL:      pkgconfig.EnvDefault("DATABASE_URL", ""),
		AuthURL:          pkgconfig.EnvDefault("AUTH_URL", ":8080"),
		AuthGRPCBindAddr: pkgconfig.EnvDefault("AUTH_GRPC_BIND_ADDR", ":9090"),
		JWTSecret:        []byte(pkgconfig.EnvDefault("JWT_SECRET", "")),
		RefreshSecret:    []byte(pkgconfig.EnvDefault("REFRESH_SECRET", "")),
	}

	pkgconfig.MustNonEmpty(cfg.DatabaseURL, "DATABASE_URL")
	pkgconfig.MustNonEmpty(cfg.AuthURL, "AUTH_URL")
	pkgconfig.MustNonEmpty(cfg.AuthGRPCBindAddr, "AUTH_GRPC_BIND_ADDR")
	pkgconfig.MustNonEmptyBytes(cfg.JWTSecret, "JWT_SECRET")
	pkgconfig.MustNonEmptyBytes(cfg.RefreshSecret, "REFRESH_SECRET")

	return cfg
}
