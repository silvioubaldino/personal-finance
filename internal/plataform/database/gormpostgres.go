package database

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"personal-finance/internal/bootstrap/environment"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func InitializeDatabase() *gorm.DB {
	dataSourceName := BuildConnectionString()

	if MigrationsEnabled() {
		if err := RunMigrations(dataSourceName, GetMigrationsPath()); err != nil {
			fmt.Printf("warning: could not run migrations: %v\n", err)
		}
	}

	gormDB := OpenGORMConnection(dataSourceName)
	configurePool(gormDB)
	return gormDB
}

// MigrationsEnabled: RUN_MIGRATIONS=false desliga as migrations no boot. O serviço api-mcp
// usa a mesma imagem da api e sobe com isso, para os dois não migrarem ao mesmo tempo.
func MigrationsEnabled() bool {
	v, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("RUN_MIGRATIONS")))
	if err != nil {
		return true
	}
	return v
}

// configurePool aplica DB_MAX_OPEN_CONNS e DB_CONN_MAX_IDLE_TIME (duração Go, ex. "2m").
// Vazios mantêm o padrão do database/sql.
func configurePool(gormDB *gorm.DB) {
	sqlDB, err := gormDB.DB()
	if err != nil {
		return
	}
	if n, err := strconv.Atoi(os.Getenv("DB_MAX_OPEN_CONNS")); err == nil && n > 0 {
		sqlDB.SetMaxOpenConns(n)
		sqlDB.SetMaxIdleConns(n)
	}
	if d, err := time.ParseDuration(os.Getenv("DB_CONN_MAX_IDLE_TIME")); err == nil && d > 0 {
		sqlDB.SetConnMaxIdleTime(d)
	}
}

func BuildConnectionString() string {
	sslMode := "require"
	if os.Getenv("ENVIRONMENT") == "local" {
		sslMode = "disable"
	}

	return fmt.Sprintf("postgresql://%s:%s@%s:%s/%s?sslmode=%s",
		os.Getenv("POSTGRES_USER"),
		os.Getenv("POSTGRES_PASSWORD"),
		os.Getenv("POSTGRES_HOST"),
		os.Getenv("POSTGRES_PORT"),
		os.Getenv("POSTGRES_DATABASE"),
		sslMode,
	)
}

func GetMigrationsPath() string {
	env := environment.GetEnvironment()
	if env == environment.Production || env == environment.Staging {
		return "file://../../db/migrations/"
	}

	return "file://db/migrations/"
}

func OpenGORMConnection(dataSourceName string) *gorm.DB {
	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  gormLogLevelFromEnv(),
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		})
	gormDB, err := gorm.Open(postgres.Open(dataSourceName), &gorm.Config{
		Logger:         newLogger,
		PrepareStmt:    true,
		TranslateError: true,
	})
	if err != nil {
		log.Fatalf("could not create gorm connection: %s", err)
	}
	return gormDB
}

func gormLogLevelFromEnv() logger.LogLevel {
	level := strings.ToLower(os.Getenv("LOG_LEVEL"))
	if level == "" {
		level = "error"
	}

	switch level {
	case "debug", "info":
		return logger.Info
	case "warn":
		return logger.Warn
	case "error", "fatal":
		return logger.Error
	case "silent":
		return logger.Silent
	default:
		return logger.Info
	}
}

func RunMigrations(dataSourceName string, migrationsPath string) error {
	m, err := migrate.New(
		migrationsPath,
		dataSourceName)
	if err != nil {
		return fmt.Errorf("could not create migrate instance: %w", err)
	}

	if err := m.Up(); err != nil {
		if !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("could not run up migrations: %w", err)
		}
		fmt.Println("no migrations found")
		return nil
	}

	fmt.Println("migrated successfully")
	return nil
}
