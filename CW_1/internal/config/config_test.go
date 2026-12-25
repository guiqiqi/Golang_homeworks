package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadDefaults(t *testing.T) {
	resetEnvironment(t)

	configuration, err := Load()

	require.NoError(t, err)
	require.Equal(t, ":8080", configuration.HTTPAddr)
	require.Equal(t, int32(10), configuration.DBMaxConns)
	require.Equal(t, int32(2), configuration.DBMinConns)
	require.Equal(t, time.Hour, configuration.DBMaxConnLifetime)
	require.Equal(t, 10*time.Second, configuration.RequestTimeout)
	require.Equal(t, 10*time.Second, configuration.ShutdownTimeout)
}

func TestLoadCustomConfiguration(t *testing.T) {
	resetEnvironment(t)
	t.Setenv("HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("DATABASE_URL", "postgres://user:password@localhost/orders?sslmode=disable")
	t.Setenv("DB_MAX_CONNS", "20")
	t.Setenv("DB_MIN_CONNS", "4")
	t.Setenv("REQUEST_TIMEOUT", "3s")
	t.Setenv("SHUTDOWN_TIMEOUT", "4s")

	configuration, err := Load()

	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:9090", configuration.HTTPAddr)
	require.Equal(t, int32(20), configuration.DBMaxConns)
	require.Equal(t, int32(4), configuration.DBMinConns)
	require.Equal(t, 3*time.Second, configuration.RequestTimeout)
	require.Equal(t, 4*time.Second, configuration.ShutdownTimeout)
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	testCases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "empty address", key: "HTTP_ADDR", value: " "},
		{name: "zero max connections", key: "DB_MAX_CONNS", value: "0"},
		{name: "negative min connections", key: "DB_MIN_CONNS", value: "-1"},
		{name: "invalid duration", key: "REQUEST_TIMEOUT", value: "never"},
		{name: "zero shutdown timeout", key: "SHUTDOWN_TIMEOUT", value: "0s"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			resetEnvironment(t)
			t.Setenv(testCase.key, testCase.value)

			_, err := Load()

			require.Error(t, err)
		})
	}
}

func TestLoadRejectsMinConnectionsAboveMax(t *testing.T) {
	resetEnvironment(t)
	t.Setenv("DB_MAX_CONNS", "1")
	t.Setenv("DB_MIN_CONNS", "2")

	_, err := Load()

	require.Error(t, err)
}

func resetEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HTTP_ADDR",
		"DATABASE_URL",
		"DB_MAX_CONNS",
		"DB_MIN_CONNS",
		"DB_MAX_CONN_LIFETIME",
		"DB_MAX_CONN_IDLE_TIME",
		"DB_HEALTH_CHECK_PERIOD",
		"DB_CONNECT_TIMEOUT",
		"REQUEST_TIMEOUT",
		"SHUTDOWN_TIMEOUT",
	} {
		t.Setenv(key, "")
	}
}
