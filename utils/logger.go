package utils

import (
	"log"

	"highload-rest-service/services"
)

// UserActionLogger записывает действия пользователей в стандартный журнал приложения.
type UserActionLogger struct {
	logger *log.Logger
}

// HTTPErrorLogger записывает ошибки HTTP, переданные фоновым обработчиком.
type HTTPErrorLogger struct {
	logger *log.Logger
}

// NewUserActionLogger создаёт регистратор действий пользователей.
func NewUserActionLogger() *UserActionLogger {
	return &UserActionLogger{logger: log.Default()}
}

// NewHTTPErrorLogger создаёт регистратор ошибок HTTP.
func NewHTTPErrorLogger() *HTTPErrorLogger {
	return &HTTPErrorLogger{logger: log.Default()}
}

// LogHTTPError записывает безопасные поля ошибочного HTTP-ответа.
func (logger *HTTPErrorLogger) LogHTTPError(event services.HTTPErrorEvent) {
	logger.logger.Printf("Асинхронная обработка HTTP-ошибки: метод=%s путь=%q статус=%d request_id=%s операция=%s причина=%s sqlite_code=%d",
		event.Method, event.Path, event.StatusCode, event.RequestID, event.Operation, event.Reason, event.SQLiteCode)
}

// LogUserAction записывает тип действия и идентификатор пользователя.
func (logger *UserActionLogger) LogUserAction(action string, userID int) {
	logger.logger.Printf("Аудит пользователя: действие=%s, ID=%d", action, userID)
}
