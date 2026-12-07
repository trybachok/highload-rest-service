package services_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"highload-rest-service/services"
)

type auditEvent struct {
	action string
	userID int
}

type blockingAuditLogger struct {
	events  chan auditEvent
	release chan struct{}
}

func (logger *blockingAuditLogger) LogUserAction(action string, userID int) {
	logger.events <- auditEvent{action: action, userID: userID}
	<-logger.release
}

func TestAuditServiceBoundsQueueAndDrainsOnShutdown(t *testing.T) {
	logger := &blockingAuditLogger{events: make(chan auditEvent, 3), release: make(chan struct{})}
	var releaseOnce sync.Once
	releaseLogger := func() { releaseOnce.Do(func() { close(logger.release) }) }
	defer releaseLogger()

	var dropped atomic.Int64
	audit, err := services.CreateAuditService(logger, 1, func() { dropped.Add(1) })
	if err != nil {
		t.Fatal(err)
	}

	go audit.LogUserAction(services.AuditActionCreateUser, 1)
	select {
	case got := <-logger.events:
		if got != (auditEvent{action: services.AuditActionCreateUser, userID: 1}) {
			t.Fatalf("первое событие = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("фоновый обработчик не получил первое событие")
	}

	enqueued := make(chan struct{})
	go func() {
		audit.LogUserAction(services.AuditActionUpdateUser, 2)
		audit.LogUserAction(services.AuditActionDeleteUser, 3)
		close(enqueued)
	}()
	select {
	case <-enqueued:
	case <-time.After(time.Second):
		t.Fatal("запись в очередь заблокировалась")
	}
	if got := dropped.Load(); got != 1 {
		t.Errorf("пропущено %d событий, ожидалось 1", got)
	}

	releaseLogger()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := audit.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	audit.LogUserAction(services.AuditActionListUsers, 0)
	if len(logger.events) != 1 {
		t.Fatalf("после остановки ожидалось одно записанное событие, получено %d", len(logger.events))
	}
	if got := <-logger.events; got != (auditEvent{action: services.AuditActionUpdateUser, userID: 2}) {
		t.Errorf("второе событие = %+v", got)
	}
}

func TestAuditShutdownStopsWaitingWhenDeadlineExpires(t *testing.T) {
	logger := &blockingAuditLogger{events: make(chan auditEvent, 1), release: make(chan struct{})}
	audit, err := services.CreateAuditService(logger, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(logger.release)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := audit.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()

	audit.LogUserAction(services.AuditActionCreateUser, 1)
	select {
	case <-logger.events:
	case <-time.After(time.Second):
		t.Fatal("запись в журнал не началась")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := audit.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ошибка остановки = %v, ожидалось истечение срока", err)
	}
}
