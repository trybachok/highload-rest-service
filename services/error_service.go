package services

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// HTTPErrorLogger записывает ошибочный HTTP-ответ в журнал приложения.
type HTTPErrorLogger interface {
	LogHTTPError(method string, path string, statusCode int)
}

// AsyncErrorService передаёт HTTP-ошибки одному фоновому обработчику.
type AsyncErrorService struct {
	logger       HTTPErrorLogger
	errorEvents  chan httpErrorEvent
	workerDone   chan struct{}
	mutex        sync.RWMutex
	closed       bool
	droppedCount atomic.Uint64
	onDrop       func()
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
		return nil, fmt.Errorf("ёмкость очереди HTTP-ошибок должна быть положительной")
	}

	service := &AsyncErrorService{
		logger:      logger,
		errorEvents: make(chan httpErrorEvent, queueCapacity),
		workerDone:  make(chan struct{}),
		onDrop:      onDrop,
	}
	go service.processHTTPErrorEvents()
	return service, nil
}

// HandleHTTPError помещает ошибку в очередь и сразу возвращает управление HTTP-обработчику.
func (service *AsyncErrorService) HandleHTTPError(method string, path string, statusCode int) {
	service.mutex.RLock()
	if service.closed {
		service.mutex.RUnlock()
		return
	}

	wasDropped := false
	select {
	case service.errorEvents <- httpErrorEvent{method: method, path: path, statusCode: statusCode}:
	default:
		service.droppedCount.Add(1)
		wasDropped = true
	}
	service.mutex.RUnlock()

	if wasDropped && service.onDrop != nil {
		service.onDrop()
	}
}

// DroppedEvents возвращает число событий, не помещённых в заполненную очередь.
func (service *AsyncErrorService) DroppedEvents() uint64 {
	return service.droppedCount.Load()
}

// Close закрывает очередь и дожидается обработки уже принятых событий.
func (service *AsyncErrorService) Close() {
	service.mutex.Lock()
	if !service.closed {
		service.closed = true
		close(service.errorEvents)
	}
	service.mutex.Unlock()
	<-service.workerDone
}

func (service *AsyncErrorService) processHTTPErrorEvents() {
	defer close(service.workerDone)
	for event := range service.errorEvents {
		service.logger.LogHTTPError(event.method, event.path, event.statusCode)
	}
}
