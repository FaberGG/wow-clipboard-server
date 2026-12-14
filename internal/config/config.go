// Package config lee la configuración del servidor desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"
)

// Config agrupa todos los parámetros del proceso.
type Config struct {
	Env             string        // development | production
	Addr            string        // dirección de escucha HTTP, p. ej. ":8080"
	DatabaseURL     string        // URL de conexión a PostgreSQL
	LogLevel        slog.Level    // debug | info | warn | error
	ShutdownTimeout time.Duration // tiempo máximo para el apagado ordenado
}

// Load construye la configuración a partir del entorno y la valida.
func Load() (Config, error) {
	cfg := Config{
		Env:  getenv("WOW_ENV", "development"),
		Addr: getenv("WOW_ADDR", ":8080"),
	}

	cfg.DatabaseURL = os.Getenv("WOW_DATABASE_URL")
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("WOW_DATABASE_URL es obligatoria")
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(getenv("WOW_LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("WOW_LOG_LEVEL: %w", err)
	}

	timeout, err := time.ParseDuration(getenv("WOW_SHUTDOWN_TIMEOUT", "15s"))
	if err != nil {
		return Config{}, fmt.Errorf("WOW_SHUTDOWN_TIMEOUT: %w", err)
	}
	cfg.ShutdownTimeout = timeout

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
