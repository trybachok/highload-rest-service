package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	// Встраивает данные часовых поясов для минимального Docker-образа.
	_ "time/tzdata"

	"highload-rest-service/handlers"
	"highload-rest-service/metrics"
	"highload-rest-service/repositories"
	"highload-rest-service/services"
	"highload-rest-service/utils"

	"github.com/gorilla/mux"
)

const (
	backgroundQueueCapacity = 1024
	shutdownTimeout         = 35 * time.Second
)

type applicationConfig struct {
	host             string
	port             int
	bearerToken      string
	databaseDriver   string
	databasePath     string
	databaseBusyTime int
	databaseJournal  string
	databaseMaxConns int
	rateLimitRPS     int
}

func main() {
	stopContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	stopForcedExit := context.AfterFunc(stopContext, func() {
		stopSignals()
		// Ограничивает остановку, даже если вывод журнала или закрытие SQLite заблокированы.
		time.Sleep(shutdownTimeout)
		os.Exit(1)
	})
	defer stopForcedExit()

	if err := run(stopContext); err != nil {
		log.Fatal(err)
	}
}

func run(stopContext context.Context) (runError error) {
	config, err := loadApplicationConfig()
	if err != nil {
		return err
	}
	bearerAuth, err := handlers.CreateBearerAuthMiddleware(config.bearerToken)
	if err != nil {
		return err
	}

	userRepository, closeRepository, err := openUserRepository(stopContext, config)
	if err != nil {
		return err
	}
	defer func() {
		if closeError := closeRepository(); closeError != nil {
			runError = errors.Join(runError, fmt.Errorf("не удалось закрыть репозиторий пользователей: %w", closeError))
		}
	}()

	rateLimiter, err := utils.CreateRateLimiter(config.rateLimitRPS)
	if err != nil {
		return fmt.Errorf("не удалось создать ограничитель запросов: %w", err)
	}
	auditService, err := services.CreateAuditService(utils.NewUserActionLogger(), backgroundQueueCapacity, metrics.RecordAuditEventDropped)
	if err != nil {
		return fmt.Errorf("не удалось создать сервис аудита: %w", err)
	}
	asyncErrorService, err := services.CreateAsyncErrorService(utils.NewHTTPErrorLogger(), backgroundQueueCapacity, metrics.RecordAsyncErrorDropped)
	if err != nil {
		return fmt.Errorf("не удалось создать фоновый обработчик HTTP-ошибок: %w", err)
	}
	userService := services.CreateUserService(userRepository, auditService)
	userHandler := handlers.CreateUserHandler(userService)

	router := mux.NewRouter()
	router.Use(utils.HTTPRequestLoggingMiddleware(asyncErrorService.HandleHTTPError))
	metrics.RegisterRoutes(router)
	router.Use(rateLimiter.Middleware)
	userHandler.RegisterRoutes(router)
	router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	}).Methods(http.MethodGet)

	server := newHTTPServer(net.JoinHostPort(config.host, strconv.Itoa(config.port)), bearerAuth(router))
	log.Printf("HTTP-сервер запущен на %s", server.Addr)
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.ListenAndServe() }()

	var serverError error
	select {
	case serverError = <-serverDone:
	case <-stopContext.Done():
	}

	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	shutdownError := server.Shutdown(shutdownContext)
	if shutdownError != nil {
		shutdownError = errors.Join(shutdownError, server.Close())
	}
	auditError := auditService.Shutdown(shutdownContext)
	httpError := asyncErrorService.Shutdown(shutdownContext)
	return errors.Join(serverError, shutdownError, auditError, httpError)
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:                         address,
		Handler:                      handler,
		DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout:            5 * time.Second,
		ReadTimeout:                  15 * time.Second,
		WriteTimeout:                 30 * time.Second,
		IdleTimeout:                  60 * time.Second,
	}
}

func loadApplicationConfig() (applicationConfig, error) {
	port, err := readPositiveInteger("APP_PORT", 8080)
	if err != nil || port > 65535 {
		return applicationConfig{}, fmt.Errorf("APP_PORT должен быть числом от 1 до 65535")
	}
	busyTimeout, err := readNonNegativeInteger("DB_BUSY_TIMEOUT_MS", 5000)
	if err != nil {
		return applicationConfig{}, err
	}
	maxConnections, err := readPositiveInteger("DB_MAX_OPEN_CONNS", 8)
	if err != nil {
		return applicationConfig{}, err
	}
	rateLimitRPS, err := readPositiveInteger("RATE_LIMIT_REQUESTS_PER_SECOND", 1000)
	if err != nil {
		return applicationConfig{}, err
	}

	return applicationConfig{
		host:             environmentValue("APP_HOST", "0.0.0.0"),
		port:             port,
		bearerToken:      os.Getenv("API_BEARER_TOKEN"),
		databaseDriver:   strings.ToLower(environmentValue("DB_DRIVER", "sqlite")),
		databasePath:     environmentValue("DB_PATH", "data/users.sqlite"),
		databaseBusyTime: busyTimeout,
		databaseJournal:  strings.ToUpper(environmentValue("DB_JOURNAL_MODE", "WAL")),
		databaseMaxConns: maxConnections,
		rateLimitRPS:     rateLimitRPS,
	}, nil
}

func openUserRepository(ctx context.Context, config applicationConfig) (repositories.UserRepository, func() error, error) {
	switch config.databaseDriver {
	case "sqlite":
		sqliteRepository, err := repositories.OpenSQLiteUserRepository(ctx, repositories.SQLiteConfig{
			Path:                    config.databasePath,
			BusyTimeoutMilliseconds: config.databaseBusyTime,
			JournalMode:             config.databaseJournal,
			MaxOpenConnections:      config.databaseMaxConns,
		})
		if err != nil {
			return nil, nil, err
		}
		return sqliteRepository, sqliteRepository.Close, nil
	default:
		return nil, nil, fmt.Errorf("неподдерживаемый тип базы данных %q", config.databaseDriver)
	}
}

func environmentValue(key, defaultValue string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return defaultValue
}

func readPositiveInteger(key string, defaultValue int) (int, error) {
	value := environmentValue(key, strconv.Itoa(defaultValue))
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s должен быть положительным целым числом", key)
	}
	return parsed, nil
}

func readNonNegativeInteger(key string, defaultValue int) (int, error) {
	value := environmentValue(key, strconv.Itoa(defaultValue))
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("%s должен быть неотрицательным целым числом", key)
	}
	return parsed, nil
}
