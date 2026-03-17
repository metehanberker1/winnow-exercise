package config

import (
	"os"
	"time"
)

// Config holds the application configuration
type Config struct {
	DeviceToken    string
	EndpointURL    string
	PollInterval   time.Duration
	OutputDir      string
	StateStorePath string
	HealthAddr     string
}

// LoadConfig reads configuration from environment variables with sensible defaults
func LoadConfig() *Config {
	cfg := &Config{
		DeviceToken:    getEnv("WINNOW_DEVICE_TOKEN", "dummy-device-token"),
		EndpointURL:    getEnv("WINNOW_ENDPOINT_URL", "http://localhost:8080/v2/manifest"),
		PollInterval:   getEnvDuration("WINNOW_POLL_INTERVAL", 5*time.Second),
		OutputDir:      getEnv("WINNOW_OUTPUT_DIR", "/tmp/winnow"),
		StateStorePath: getEnv("WINNOW_STATE_STORE_PATH", "/tmp/winnow_state.json"),
		HealthAddr:     getEnv("WINNOW_HEALTH_ADDR", ":9090"),
	}
	return cfg
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if d, err := time.ParseDuration(value); err == nil {
			return d
		}
	}
	return fallback
}
