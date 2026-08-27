package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	HTTPAddr             string
	LogLevel             string
	Domain               string
	HealthObservationTTL time.Duration
}

func Load() (Config, error) {
	ttl, err := time.ParseDuration(env("HEALTH_OBSERVATION_TTL", "30s"))
	if err != nil || ttl <= 0 {
		ttl = 30 * time.Second
	}
	c := Config{HTTPAddr: env("HTTP_ADDR", ":8096"), LogLevel: env("LOG_LEVEL", "INFO"), Domain: env("TIME_DOMAIN", "default"), HealthObservationTTL: ttl}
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
