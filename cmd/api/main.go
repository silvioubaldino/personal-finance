package main

import (
	"context"
	"fmt"
	"os"

	"personal-finance/internal/app"
	"personal-finance/internal/bootstrap/environment"
	mcpboot "personal-finance/internal/bootstrap/mcp"
	"personal-finance/internal/bootstrap/registry"
	"personal-finance/internal/infrastructure/gateway"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/database"
	"personal-finance/pkg/log"
	"personal-finance/pkg/metrics"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Error("error running app", log.Err(err))
		os.Exit(1)
	}
}

func configureLogger() log.Logger {
	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}

	logFormat := os.Getenv("LOG_FORMAT")
	if logFormat == "" {
		// Production emits JSON so Google Cloud Logging parses severity and
		// structured fields; other environments keep human-readable text.
		if environment.IsProduction() {
			logFormat = "json"
		} else {
			logFormat = "text"
		}
	}

	logger := log.New(
		log.WithLevel(logLevel),
		log.WithFormat(logFormat),
	)

	log.SetGlobalLogger(logger)

	return logger
}

func run() error {
	err := godotenv.Load(".env")
	if err != nil {
		log.Error("error reading '.env' file:", log.Err(err))
	}

	logger := configureLogger()

	ctx := context.Background()
	shutdownMetrics, err := metrics.InitMeterProvider(ctx, serviceName())
	if err != nil {
		log.Error("error initializing meter provider", log.Err(err))
	} else {
		defer func() {
			if err := shutdownMetrics(context.Background()); err != nil {
				log.Error("error shutting down meter provider", log.Err(err))
			}
		}()
	}

	if isMCPMode() {
		return runMCP(logger)
	}

	db, err := database.InitializeDatabase()
	if err != nil {
		return fmt.Errorf("error initializing database: %w", err)
	}

	r, err := app.New(app.Config{
		DB:            db,
		Authenticator: authentication.NewFirebaseAuth(),
		Logger:        logger,
	})
	if err != nil {
		return fmt.Errorf("error building application: %w", err)
	}

	log.Info("application started")

	if err := r.Run(); err != nil {
		log.Error("error running web application", log.Err(err))
		return fmt.Errorf("error running web application: %w", err)
	}
	return nil
}

func isMCPMode() bool { return os.Getenv("MODE") == "mcp" }

func serviceName() string {
	if isMCPMode() {
		return "personal-finance-mcp"
	}
	return "personal-finance"
}

func runMCP(logger log.Logger) error {
	for k, v := range map[string]string{"DB_MAX_OPEN_CONNS": "10", "DB_CONN_MAX_IDLE_TIME": "2m"} {
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	db, err := database.InitializeDatabase()
	if err != nil {
		return fmt.Errorf("error initializing database: %w", err)
	}
	claims := gateway.NewFirebaseGateway(authentication.NewFirebaseAuth().AuthClient())
	r, err := mcpboot.NewEngine(registry.NewRegistry(db), logger, claims)
	if err != nil {
		return fmt.Errorf("error building mcp server: %w", err)
	}
	log.Info("mcp server started")
	if err := r.Run(); err != nil {
		return fmt.Errorf("error running mcp server: %w", err)
	}
	return nil
}
