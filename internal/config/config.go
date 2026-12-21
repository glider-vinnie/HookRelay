package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"
)

const (
	defaultAppEnv       = "development"
	defaultHTTPAddr     = ":8080"
	defaultReadTimeout  = 5 * time.Second
	defaultWriteTimeout = 10 * time.Second
	defaultIdleTimeout  = 60 * time.Second
	defaultDatabaseURL  = "postgres://hookrelay:hookrelay_dev_password@localhost:5432/hookrelay?sslmode=disable"
	defaultRedisAddr    = "localhost:6379"
	defaultRedisDB      = 0
)

// Config contains the application settings sourced from the environment.
type Config struct {
	AppEnv        string
	HTTPAddr      string
	ReadTimeout   time.Duration
	WriteTimeout  time.Duration
	IdleTimeout   time.Duration
	DatabaseURL   string
	RedisAddr     string
	RedisPassword string
	RedisDB       int
}

// Load reads and validates application configuration from environment variables.
func Load() (Config, error) {
	readTimeout, err := durationFromEnv("READ_TIMEOUT", defaultReadTimeout)
	if err != nil {
		return Config{}, err
	}

	writeTimeout, err := durationFromEnv("WRITE_TIMEOUT", defaultWriteTimeout)
	if err != nil {
		return Config{}, err
	}

	idleTimeout, err := durationFromEnv("IDLE_TIMEOUT", defaultIdleTimeout)
	if err != nil {
		return Config{}, err
	}

	databaseURL := stringFromEnv("DATABASE_URL", defaultDatabaseURL)
	if err := validateDatabaseURL(databaseURL); err != nil {
		return Config{}, err
	}

	redisAddr := stringFromEnv("REDIS_ADDR", defaultRedisAddr)
	if err := validateRedisAddr(redisAddr); err != nil {
		return Config{}, err
	}

	redisDB, err := intFromEnv("REDIS_DB", defaultRedisDB)
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppEnv:        stringFromEnv("APP_ENV", defaultAppEnv),
		HTTPAddr:      stringFromEnv("HTTP_ADDR", defaultHTTPAddr),
		ReadTimeout:   readTimeout,
		WriteTimeout:  writeTimeout,
		IdleTimeout:   idleTimeout,
		DatabaseURL:   databaseURL,
		RedisAddr:     redisAddr,
		RedisPassword: stringFromEnv("REDIS_PASSWORD", ""),
		RedisDB:       redisDB,
	}, nil
}

func stringFromEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

func durationFromEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", key)
	}

	return duration, nil
}

func intFromEnv(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if parsed < 0 {
		return 0, fmt.Errorf("%s must not be negative", key)
	}

	return parsed, nil
}

func validateDatabaseURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("DATABASE_URL is invalid")
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return fmt.Errorf("DATABASE_URL must use postgres or postgresql scheme")
	}
	if parsed.Host == "" {
		return fmt.Errorf("DATABASE_URL must include a host")
	}

	return nil
}

func validateRedisAddr(value string) error {
	host, port, err := net.SplitHostPort(value)
	if err != nil || host == "" {
		return fmt.Errorf("REDIS_ADDR must be a host and port")
	}

	parsedPort, err := strconv.Atoi(port)
	if err != nil || parsedPort < 1 || parsedPort > 65535 {
		return fmt.Errorf("REDIS_ADDR must include a port between 1 and 65535")
	}

	return nil
}
