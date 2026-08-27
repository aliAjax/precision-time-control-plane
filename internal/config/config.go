package config

import (
	"fmt"
	"os"
)

type Config struct {
	HTTPAddr string
	LogLevel string
	Domain   string
}

func Load() (Config, error) {
	c := Config{HTTPAddr: env("HTTP_ADDR", ":8096"), LogLevel: env("LOG_LEVEL", "INFO"), Domain: env("TIME_DOMAIN", "default")}
	if c.HTTPAddr == "" {
		return c, fmt.Errorf("HTTP_ADDR must not be empty")
	}
	return c, nil
}
func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
