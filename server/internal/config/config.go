package config

import (
	"os"
	"strings"
)

// Config is runtime configuration for the Go Relate owner + voice tool gateway.
type Config struct {
	Env        string
	HTTPAddr   string
	StorePath  string
	LogLevel   string
	LogFormat  string
	ServiceName string
}

// Load reads env vars (see .env.example).
func Load() Config {
	return Config{
		Env:         getenv("RIPPLEOPS_ENV", "development"),
		HTTPAddr:    getenv("RIPPLEOPS_HTTP_ADDR", ":8080"),
		StorePath:   getenv("RIPPLEOPS_STORE_PATH", "./data/rippleops-store"),
		LogLevel:    getenv("RIPPLEOPS_LOG_LEVEL", "info"),
		LogFormat:   getenv("RIPPLEOPS_LOG_FORMAT", "json"),
		ServiceName: getenv("OTEL_SERVICE_NAME", "rippleops-server"),
	}
}

func getenv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
