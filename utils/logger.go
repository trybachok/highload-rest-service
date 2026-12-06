package utils

import "log"

// UserActionLogger записывает действия пользователей в стандартный журнал приложения.
type UserActionLogger struct {
	logger *log.Logger
}

// NewUserActionLogger создаёт регистратор действий пользователей.
func NewUserActionLogger() *UserActionLogger {
	return &UserActionLogger{logger: log.Default()}
}

// LogUserAction записывает тип действия и идентификатор пользователя.
func (logger *UserActionLogger) LogUserAction(action string, userID int) {
	logger.logger.Printf("Аудит пользователя: действие=%s, ID=%d", action, userID)
}
