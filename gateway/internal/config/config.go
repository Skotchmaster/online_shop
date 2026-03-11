package config

import pkgconfig "github.com/Skotchmaster/online_shop/pkg/config"

type Config struct {
	ListenAddr string
	AuthURL    string
	CatalogURL string
	CartURL    string
	OrderURL   string
	SearchURL  string
}

func Load() *Config {
	cfg := &Config{
		ListenAddr: pkgconfig.EnvDefault("GATEWAY_ADDR", ":8080"),
		AuthURL:    pkgconfig.EnvDefault("AUTH_URL", ""),
		CatalogURL: pkgconfig.EnvDefault("CATALOG_URL", ""),
		CartURL:    pkgconfig.EnvDefault("CART_URL", ""),
		OrderURL:   pkgconfig.EnvDefault("ORDER_URL", ""),
	}
	pkgconfig.MustNonEmpty(cfg.AuthURL, "AUTH_URL")
	pkgconfig.MustNonEmpty(cfg.CatalogURL, "CATALOG_URL")
	pkgconfig.MustNonEmpty(cfg.CartURL, "CART_URL")
	pkgconfig.MustNonEmpty(cfg.OrderURL, "ORDER_URL")
	return cfg
}
