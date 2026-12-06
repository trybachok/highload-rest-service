package services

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

type auditService struct {
	logger AuditLogger
}

// CreateAuditService создаёт сервис аудита с переданным журналом.
func CreateAuditService(logger AuditLogger) AuditService {
	return &auditService{logger: logger}
}

func (service *auditService) LogUserAction(action string, userID int) {
	go service.logger.LogUserAction(action, userID)
}
