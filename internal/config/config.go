package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config contains settings needed by the OrderSync application.
type Config struct {
	AppEnv      string
	HTTPPort    int
	DatabaseURL string
}

// Load reads configuration values from environment variables.
func Load() (Config, error) {
	portValue := getEnv("HTTP_PORT", "8080")

	port, err := strconv.Atoi(portValue)
	if err != nil {
		return Config{}, fmt.Errorf(
			"HTTP_PORT must be a valid number: %w",
			err,
		)
	}

	if port < 1 || port > 65535 {
		return Config{}, fmt.Errorf(
			"HTTP_PORT must be between 1 and 65535",
		)
	}

	databaseURL := getEnv(
		"DATABASE_URL",
		"postgres://ordersync:ordersync@localhost:5433/ordersync?sslmode=disable",
	)

	if strings.TrimSpace(databaseURL) == "" {
		return Config{}, fmt.Errorf(
			"DATABASE_URL cannot be empty",
		)
	}

	cfg := Config{
		AppEnv:      getEnv("APP_ENV", "development"),
		HTTPPort:    port,
		DatabaseURL: databaseURL,
	}

	return cfg, nil
}

// getEnv returns the environment variable value.
// If the variable does not exist, it returns the provided fallback.
func getEnv(key string, fallback string) string {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	return value
}
