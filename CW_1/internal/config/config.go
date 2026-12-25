package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr            string
	DatabaseURL         string
	DBMaxConns          int32
	DBMinConns          int32
	DBMaxConnLifetime   time.Duration
	DBMaxConnIdleTime   time.Duration
	DBHealthCheckPeriod time.Duration
	DBConnectTimeout    time.Duration
	RequestTimeout      time.Duration
	ShutdownTimeout     time.Duration
}

func Load() (Config, error) {
	value := Config{
		HTTPAddr: envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL: envOrDefault(
			"DATABASE_URL",
			"postgres://order_service:order_service@localhost:5432/order_service?sslmode=disable",
		),
	}

	var err error
	if value.DBMaxConns, err = positiveInt32Env("DB_MAX_CONNS", 10); err != nil {
		return Config{}, err
	}
	if value.DBMinConns, err = nonNegativeInt32Env("DB_MIN_CONNS", 2); err != nil {
		return Config{}, err
	}
	if value.DBMaxConnLifetime, err = positiveDurationEnv("DB_MAX_CONN_LIFETIME", time.Hour); err != nil {
		return Config{}, err
	}
	if value.DBMaxConnIdleTime, err = positiveDurationEnv("DB_MAX_CONN_IDLE_TIME", 30*time.Minute); err != nil {
		return Config{}, err
	}
	if value.DBHealthCheckPeriod, err = positiveDurationEnv("DB_HEALTH_CHECK_PERIOD", 30*time.Second); err != nil {
		return Config{}, err
	}
	if value.DBConnectTimeout, err = positiveDurationEnv("DB_CONNECT_TIMEOUT", 5*time.Second); err != nil {
		return Config{}, err
	}
	if value.RequestTimeout, err = positiveDurationEnv("REQUEST_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if value.ShutdownTimeout, err = positiveDurationEnv("SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}

	if strings.TrimSpace(value.HTTPAddr) == "" {
		return Config{}, fmt.Errorf("HTTP_ADDR must not be empty")
	}
	if strings.TrimSpace(value.DatabaseURL) == "" {
		return Config{}, fmt.Errorf("DATABASE_URL must not be empty")
	}
	if value.DBMinConns > value.DBMaxConns {
		return Config{}, fmt.Errorf("DB_MIN_CONNS must not exceed DB_MAX_CONNS")
	}

	return value, nil
}

func envOrDefault(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func positiveInt32Env(key string, fallback int32) (int32, error) {
	parsed, err := strconv.ParseInt(envOrDefault(key, strconv.FormatInt(int64(fallback), 10)), 10, 32)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return int32(parsed), nil
}

func nonNegativeInt32Env(key string, fallback int32) (int32, error) {
	parsed, err := strconv.ParseInt(envOrDefault(key, strconv.FormatInt(int64(fallback), 10)), 10, 32)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return int32(parsed), nil
}

func positiveDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	parsed, err := time.ParseDuration(envOrDefault(key, fallback.String()))
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}
