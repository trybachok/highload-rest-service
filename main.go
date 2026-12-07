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
	"github.com/redis/go-redis/v9"
)

const (
	backgroundQueueCapacity = 1024
	shutdownTimeout         = 35 * time.Second
	readinessTimeout        = time.Second
)

type userStorage interface {
	repositories.UserRepository
	CheckReady(context.Context) error
	Close() error
}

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
	redisURL         string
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

	userRepository, err := openUserRepository(stopContext, config)
	if err != nil {
		return err
	}
	defer func() {
		if closeError := userRepository.Close(); closeError != nil {
			runError = errors.Join(runError, fmt.Errorf("не удалось закрыть репозиторий пользователей: %w", closeError))
		}
	}()

	var repository repositories.UserRepository = userRepository
	if config.redisURL != "" {
		options, err := redis.ParseURL(config.redisURL)
		if err != nil {
			return errors.New("REDIS_URL должен содержать корректный адрес Redis")
		}
		options.MaxRetries = -1
		options.DialerRetries = 1
		options.DialTimeout = 100 * time.Millisecond
		options.ReadTimeout = 100 * time.Millisecond
		options.WriteTimeout = 100 * time.Millisecond
		options.PoolTimeout = 100 * time.Millisecond
		options.ContextTimeoutEnabled = true
		client := redis.NewClient(options)
		defer func() {
			if err := client.Close(); err != nil {
				runError = errors.Join(runError, fmt.Errorf("не удалось закрыть соединения Redis: %w", err))
			}
		}()
		cached := repositories.NewCachedUserRepository(userRepository, client, services.DefaultUserPageLimit+1)
		defer cached.Stop()
		repository = cached
	}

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
	userService := services.CreateUserService(repository, auditService)
	router := newApplicationRouter(userService, rateLimiter, userRepository.CheckReady, asyncErrorService.HandleHTTPError)
	server := newHTTPServer(net.JoinHostPort(config.host, strconv.Itoa(config.port)), utils.RequestIDMiddleware(bearerAuth(router)))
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

func newApplicationRouter(
	userService services.UserService,
	rateLimiter *utils.RateLimiter,
	checkReady func(context.Context) error,
	handleHTTPError func(services.HTTPErrorEvent),
) *mux.Router {
	router := mux.NewRouter()
	requestLogging := utils.HTTPRequestLoggingMiddleware(handleHTTPError)
	router.Use(requestLogging)
	metrics.RegisterRoutes(router)
	for _, route := range handlers.CreateUserHandler(userService).RegisterRoutes(router) {
		route.Handler(rateLimiter.Middleware(route.GetHandler()))
	}
	router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	}).Methods(http.MethodGet)
	router.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		if err := checkReady(ctx); err != nil {
			utils.RecordRequestError(r, "check_readiness", err)
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	}).Methods(http.MethodGet)

	// Gorilla Mux вызывает обработчики ошибок маршрутизации вне цепочки router.Use.
	wrapRoutingError := func(handler http.Handler) http.Handler {
		return requestLogging(metrics.RequestMiddleware(rateLimiter.Middleware(handler)))
	}
	router.NotFoundHandler = wrapRoutingError(router.NotFoundHandler)
	router.MethodNotAllowedHandler = wrapRoutingError(router.MethodNotAllowedHandler)
	return router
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
		redisURL:         environmentValue("REDIS_URL", ""),
	}, nil
}

func openUserRepository(ctx context.Context, config applicationConfig) (userStorage, error) {
	switch config.databaseDriver {
	case "sqlite":
		sqliteRepository, err := repositories.OpenSQLiteUserRepository(ctx, repositories.SQLiteConfig{
			Path:                    config.databasePath,
			BusyTimeoutMilliseconds: config.databaseBusyTime,
			JournalMode:             config.databaseJournal,
			MaxOpenConnections:      config.databaseMaxConns,
		})
		if err != nil {
			return nil, err
		}
		return sqliteRepository, nil
	default:
		return nil, fmt.Errorf("неподдерживаемый тип базы данных %q", config.databaseDriver)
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
