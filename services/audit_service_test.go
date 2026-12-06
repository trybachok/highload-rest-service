package services_test

import (
	"testing"
	"time"

	"highload-rest-service/services"
)

type auditEvent struct {
	action string
	userID int
}

type blockingAuditLogger struct {
	events    chan auditEvent
	release   chan struct{}
	completed chan struct{}
}

func (logger *blockingAuditLogger) LogUserAction(action string, userID int) {
	logger.events <- auditEvent{action: action, userID: userID}
	<-logger.release
	close(logger.completed)
}

// TestAuditServiceLogsUserActionsAsynchronously проверяет асинхронную запись действия и ID пользователя.
func TestAuditServiceLogsUserActionsAsynchronously(t *testing.T) {
	testCases := []struct {
		name   string
		action string
	}{
		{name: "создание", action: "CREATE"},
		{name: "обновление", action: "UPDATE"},
		{name: "удаление", action: "DELETE"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			const userID = 42
			t.Logf("Проверяется асинхронная запись действия %s для пользователя с ID %d", testCase.action, userID)

			logger := &blockingAuditLogger{
				events:    make(chan auditEvent, 1),
				release:   make(chan struct{}),
				completed: make(chan struct{}),
			}
			auditService := services.CreateAuditService(logger)
			serviceCallCompleted := make(chan struct{})
			go func() {
				auditService.LogUserAction(testCase.action, userID)
				close(serviceCallCompleted)
			}()

			select {
			case <-serviceCallCompleted:
				t.Log("Вызов сервиса завершился, пока логгер ещё выполнял запись")
			case <-time.After(time.Second):
				close(logger.release)
				<-serviceCallCompleted
				t.Fatal("вызов сервиса ожидал завершения записи вместо асинхронного запуска")
			}

			select {
			case actualEvent := <-logger.events:
				if actualEvent.action != testCase.action || actualEvent.userID != userID {
					close(logger.release)
					<-logger.completed
					t.Fatalf("записано событие %+v, ожидалось действие %s и ID %d", actualEvent, testCase.action, userID)
				}
				t.Logf("Логгер получил действие %s и ID пользователя %d", actualEvent.action, actualEvent.userID)
			case <-time.After(time.Second):
				close(logger.release)
				t.Fatal("сервис не передал событие логгеру")
			}

			close(logger.release)
			select {
			case <-logger.completed:
				t.Log("Фоновая запись завершилась после освобождения логгера")
			case <-time.After(time.Second):
				t.Fatal("фоновая запись не завершилась")
			}
		})
	}
}
