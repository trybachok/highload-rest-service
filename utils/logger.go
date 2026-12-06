package utils

import "log"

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

// LogHTTPError записывает метод, путь и статус обработанной ошибки HTTP.
func (logger *HTTPErrorLogger) LogHTTPError(method string, path string, statusCode int) {
	logger.logger.Printf("Асинхронная обработка HTTP-ошибки: метод=%s путь=%q статус=%d", method, path, statusCode)
}

// LogUserAction записывает тип действия и идентификатор пользователя.
func (logger *UserActionLogger) LogUserAction(action string, userID int) {
	logger.logger.Printf("Аудит пользователя: действие=%s, ID=%d", action, userID)
}
