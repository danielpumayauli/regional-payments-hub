package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dpumayauli/regional-payments-hub/internal/application"
	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/openpay"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/wompi"
	apphttp "github.com/dpumayauli/regional-payments-hub/internal/infrastructure/http"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/persistence"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := persistence.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to initialize postgresql", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// Repositories
	userRepo := persistence.NewUserRepository(db.Pool)
	paymentRepo := persistence.NewPaymentRepository(db.Pool)

	// Payment gateway adapters (Port & Adapter pattern)
	gatewayHTTPClient := &http.Client{Timeout: 10 * time.Second}
	openpayClient := openpay.NewClient(cfg.GatewayMode, cfg.Openpay, gatewayHTTPClient)
	wompiClient := wompi.NewClient(cfg.GatewayMode, cfg.Wompi, gatewayHTTPClient)
	gatewayRegistry := gateways.NewRegistry(openpayClient, wompiClient)

	// Application services
	userService := application.NewUserService(userRepo)
	paymentService := application.NewPaymentService(paymentRepo, userRepo, gatewayRegistry)

	// HTTP handlers & router
	router := apphttp.NewRouter(apphttp.RouterDeps{
		Logger:         logger,
		HealthHandler:  apphttp.NewHealthHandler(db, cfg.AppEnv, string(cfg.GatewayMode)),
		UserHandler:    apphttp.NewUserHandler(userService, logger),
		PaymentHandler: apphttp.NewPaymentHandler(paymentService, logger),
		WebhookHandler: apphttp.NewWebhookHandler(paymentService, logger),
		SwaggerHandler: apphttp.NewSwaggerHandler(),
	})

	server := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting http server",
			"port", cfg.AppPort,
			"env", cfg.AppEnv,
			"gateway_mode", cfg.GatewayMode,
			"swagger_url", "http://localhost:"+cfg.AppPort+"/swagger/",
		)
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case serveErr := <-errCh:
		logger.Error("http server error", "error", serveErr)
		os.Exit(1)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}
