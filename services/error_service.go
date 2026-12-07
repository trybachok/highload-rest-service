package services

import (
	"context"
	"errors"
)

// HTTPErrorLogger записывает ошибочный HTTP-ответ в журнал приложения.
type HTTPErrorLogger interface {
	LogHTTPError(method string, path string, statusCode int)
}

// AsyncErrorService передаёт HTTP-ошибки одному фоновому обработчику.
type AsyncErrorService struct {
	queue *backgroundQueue[httpErrorEvent]
}

type httpErrorEvent struct {
	method     string
	path       string
	statusCode int
}

// CreateAsyncErrorService создаёт фоновый обработчик с ограниченной очередью.
func CreateAsyncErrorService(logger HTTPErrorLogger, queueCapacity int, onDrop func()) (*AsyncErrorService, error) {
	if logger == nil {
		return nil, errors.New("журнал HTTP-ошибок не задан")
	}
	if queueCapacity <= 0 {
		return nil, errors.New("ёмкость очереди HTTP-ошибок должна быть положительной")
	}
	queue := newBackgroundQueue(queueCapacity, func(event httpErrorEvent) {
		logger.LogHTTPError(event.method, event.path, event.statusCode)
	}, onDrop)
	return &AsyncErrorService{queue: queue}, nil
}

// HandleHTTPError помещает ошибку в очередь и сразу возвращает управление HTTP-обработчику.
func (service *AsyncErrorService) HandleHTTPError(method string, path string, statusCode int) {
	service.queue.enqueue(httpErrorEvent{method: method, path: path, statusCode: statusCode})
}

// DroppedEvents возвращает число событий, не помещённых в заполненную очередь.
func (service *AsyncErrorService) DroppedEvents() uint64 {
	return service.queue.dropped.Load()
}

// Close закрывает очередь и дожидается обработки уже принятых событий.
func (service *AsyncErrorService) Close() {
	_ = service.Shutdown(context.Background())
}

// Shutdown закрывает очередь ошибок и ждёт завершения обработки до отмены контекста.
func (service *AsyncErrorService) Shutdown(ctx context.Context) error {
	return service.queue.shutdown(ctx)
}
