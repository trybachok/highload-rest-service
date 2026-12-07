package services

import (
	"context"
	"errors"
)

const (
	// AuditActionListUsers обозначает получение списка пользователей.
	AuditActionListUsers = "LIST"
	// AuditActionGetUser обозначает получение пользователя по ID.
	AuditActionGetUser = "GET"
	// AuditActionCreateUser обозначает создание пользователя.
	AuditActionCreateUser = "CREATE"
	// AuditActionUpdateUser обозначает обновление пользователя.
	AuditActionUpdateUser = "UPDATE"
	// AuditActionDeleteUser обозначает удаление пользователя.
	AuditActionDeleteUser = "DELETE"
)

// AuditLogger записывает действие пользователя в журнал аудита.
type AuditLogger interface {
	LogUserAction(action string, userID int)
}

// AuditService асинхронно передаёт действия пользователей в журнал аудита.
type AuditService interface {
	LogUserAction(action string, userID int)
}

// AsyncAuditService передаёт события аудита одному фоновому обработчику.
type AsyncAuditService struct {
	queue *backgroundQueue[userAuditEvent]
}

type userAuditEvent struct {
	action string
	userID int
}

// CreateAuditService запускает фоновый обработчик аудита с ограниченной очередью.
func CreateAuditService(logger AuditLogger, queueCapacity int, onDrop func()) (*AsyncAuditService, error) {
	if logger == nil {
		return nil, errors.New("журнал аудита не задан")
	}
	if queueCapacity <= 0 {
		return nil, errors.New("ёмкость очереди аудита должна быть положительной")
	}
	queue := newBackgroundQueue(queueCapacity, func(event userAuditEvent) {
		logger.LogUserAction(event.action, event.userID)
	}, onDrop)
	return &AsyncAuditService{queue: queue}, nil
}

func (service *AsyncAuditService) LogUserAction(action string, userID int) {
	service.queue.enqueue(userAuditEvent{action: action, userID: userID})
}

// Shutdown закрывает очередь аудита и ждёт завершения обработки до отмены контекста.
func (service *AsyncAuditService) Shutdown(ctx context.Context) error {
	return service.queue.shutdown(ctx)
}
