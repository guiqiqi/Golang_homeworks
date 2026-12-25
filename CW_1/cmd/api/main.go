// @title Order Service API
// @version 1.0.0
// @description Backend service for creating and managing orders in PostgreSQL.
// @BasePath /
// @Accept json
// @Produce json
// @tag.name health
// @tag.description Service and database availability
// @tag.name orders
// @tag.description Order management
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/database"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("application stopped with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	configuration, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	signalContext, stopSignals := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stopSignals()

	connectContext, cancelConnect := context.WithTimeout(signalContext, configuration.DBConnectTimeout)
	pool, err := database.Open(connectContext, database.Settings{
		URL:               configuration.DatabaseURL,
		MaxConns:          configuration.DBMaxConns,
		MinConns:          configuration.DBMinConns,
		MaxConnLifetime:   configuration.DBMaxConnLifetime,
		MaxConnIdleTime:   configuration.DBMaxConnIdleTime,
		HealthCheckPeriod: configuration.DBHealthCheckPeriod,
	})
	cancelConnect()
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer func() {
		pool.Close()
		logger.Info("database pool closed")
	}()

	repository := postgres.NewOrderRepository(pool)
	orderService := service.NewOrderService(repository)
	router := handler.NewRouter(orderService, logger, pool.Ping, configuration.RequestTimeout)

	server := &http.Server{
		Addr:              configuration.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       configuration.RequestTimeout + 5*time.Second,
		WriteTimeout:      configuration.RequestTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverError := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", slog.String("address", configuration.HTTPAddr))
		serverError <- server.ListenAndServe()
	}()

	select {
	case listenErr := <-serverError:
		if errors.Is(listenErr, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", listenErr)
	case <-signalContext.Done():
		logger.Info("shutdown signal received")
	}

	shutdownContext, cancelShutdown := context.WithTimeout(
		context.Background(),
		configuration.ShutdownTimeout,
	)
	defer cancelShutdown()

	if err := server.Shutdown(shutdownContext); err != nil {
		if closeErr := server.Close(); closeErr != nil {
			return fmt.Errorf("graceful shutdown failed: %v; forced close failed: %w", err, closeErr)
		}
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}

	listenErr := <-serverError
	if listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP during shutdown: %w", listenErr)
	}
	logger.Info("HTTP server stopped gracefully")

	return nil
}
