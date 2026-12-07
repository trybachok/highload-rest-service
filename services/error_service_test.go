package services_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"highload-rest-service/services"
)

type blockingHTTPErrorLogger struct {
	started chan services.HTTPErrorEvent
	release chan struct{}
}

func (logger *blockingHTTPErrorLogger) LogHTTPError(event services.HTTPErrorEvent) {
	logger.started <- event
	<-logger.release
}

// TestAsyncErrorServiceProcessesHTTPErrorInBackground проверяет, что HTTP-ответ не ждёт завершения обработки ошибки.
func TestAsyncErrorServiceProcessesHTTPErrorInBackground(t *testing.T) {
	t.Log("Проверяется асинхронная обработка ошибки HTTP без ожидания логгера")

	logger := &blockingHTTPErrorLogger{
		started: make(chan services.HTTPErrorEvent, 1),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	releaseLogger := func() { releaseOnce.Do(func() { close(logger.release) }) }
	errorService, err := services.CreateAsyncErrorService(logger, 1, nil)
	if err != nil {
		t.Fatalf("не удалось создать асинхронный обработчик ошибок: %v", err)
	}
	defer func() {
		releaseLogger()
		errorService.Close()
	}()

	handlerReturned := make(chan struct{})
	event := services.HTTPErrorEvent{
		Method: "GET", Path: "/api/users", StatusCode: 500,
		RequestID: "test-request", Operation: "list_users", Reason: "database_closed",
	}
	go func() {
		errorService.HandleHTTPError(event)
		close(handlerReturned)
	}()

	select {
	case actualError := <-logger.started:
		if actualError != event {
			t.Errorf("обработана ошибка %+v, ожидалась %+v", actualError, event)
		}
	case <-time.After(time.Second):
		t.Fatal("асинхронный обработчик не получил HTTP-ошибку за одну секунду")
	}

	select {
	case <-handlerReturned:
		t.Log("HTTP-обработчик завершился, пока фоновый логгер ещё ожидал")
	case <-time.After(time.Second):
		t.Fatal("HTTP-обработчик ожидал завершения фонового логгера")
	}
	releaseLogger()
	errorService.Close()
}

// TestAsyncErrorServiceCountsDroppedErrors проверяет учёт ошибок при заполненной очереди.
func TestAsyncErrorServiceCountsDroppedErrors(t *testing.T) {
	t.Log("Проверяется, что переполнение ограниченной очереди учитывается и не блокирует HTTP-обработчик")

	logger := &blockingHTTPErrorLogger{
		started: make(chan services.HTTPErrorEvent, 2),
		release: make(chan struct{}),
	}
	var releaseOnce sync.Once
	releaseLogger := func() { releaseOnce.Do(func() { close(logger.release) }) }
	var droppedEventCount atomic.Int64
	errorService, err := services.CreateAsyncErrorService(logger, 1, func() {
		droppedEventCount.Add(1)
	})
	if err != nil {
		t.Fatalf("не удалось создать асинхронный обработчик ошибок: %v", err)
	}
	defer func() {
		releaseLogger()
		errorService.Close()
	}()

	event := services.HTTPErrorEvent{Method: "GET", Path: "/users", StatusCode: 500}
	errorService.HandleHTTPError(event)
	select {
	case <-logger.started:
	case <-time.After(time.Second):
		t.Fatal("фоновый логгер не начал обработку первой ошибки")
	}
	errorService.HandleHTTPError(event)
	errorService.HandleHTTPError(event)

	if got := errorService.DroppedEvents(); got != 1 {
		t.Errorf("число пропущенных событий = %d, ожидалось 1", got)
	}
	if got := droppedEventCount.Load(); got != 1 {
		t.Errorf("счётчик переполнения получил %d событий, ожидалось 1", got)
	}
	releaseLogger()
	errorService.Close()
	t.Log("Одно событие обработано, одно ожидает в очереди, третье учтено как переполнение")
}

// TestCreateAsyncErrorServiceRejectsInvalidQueueCapacity проверяет проверку размера очереди.
func TestCreateAsyncErrorServiceRejectsInvalidQueueCapacity(t *testing.T) {
	t.Log("Проверяется, что обработчик не создаётся с нулевой или отрицательной ёмкостью очереди")

	logger := &blockingHTTPErrorLogger{started: make(chan services.HTTPErrorEvent), release: make(chan struct{})}
	for _, queueCapacity := range []int{0, -1} {
		if _, err := services.CreateAsyncErrorService(logger, queueCapacity, nil); err == nil {
			t.Errorf("ёмкость очереди %d принята без ошибки", queueCapacity)
		}
	}
	t.Log("Некорректные размеры очереди отклонены")
}
