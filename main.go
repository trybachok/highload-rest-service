package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	"highload-rest-service/handlers"
	"highload-rest-service/repositories"
	"highload-rest-service/services"

	"github.com/gorilla/mux"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	databasePath := os.Getenv("DB_PATH")
	if databasePath == "" {
		databasePath = "data/users.sqlite"
	}

	sqliteUserRepository, err := repositories.OpenSQLiteUserRepository(context.Background(), databasePath)
	if err != nil {
		return err
	}
	defer sqliteUserRepository.Close()

	var userRepository repositories.UserRepository = sqliteUserRepository
	userService := services.CreateUserService(userRepository)
	userHandler := handlers.CreateUserHandler(userService)

	router := mux.NewRouter()
	userHandler.RegisterRoutes(router)
	router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	}).Methods(http.MethodGet)

	server := &http.Server{
		Addr:    ":8080",
		Handler: router,
	}
	log.Printf("HTTP-сервер запущен на %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
