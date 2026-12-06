package utils

import "log"

// NewLogger возвращает стандартный регистратор для журналирования событий сервиса
func NewLogger() *log.Logger {
	return log.Default()
}
