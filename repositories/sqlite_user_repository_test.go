package repositories_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"highload-rest-service/models"
	"highload-rest-service/repositories"
)

// TestSQLiteUserRepositoryPersistsUsers проверяет операции создания, чтения, обновления и удаления в SQLite.
func TestSQLiteUserRepositoryPersistsUsers(t *testing.T) {
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "users.sqlite")
	repository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(databasePath))
	if err != nil {
		t.Fatalf("не удалось открыть базу данных: %v", err)
	}
	defer repository.Close()

	createdUser, err := repository.CreateUser(ctx, models.User{
		Name:  "Анна Иванова",
		Email: "anna.ivanova@example.com",
	})
	if err != nil {
		t.Fatalf("не удалось создать пользователя: %v", err)
	}
	if createdUser.ID == 0 {
		t.Fatal("созданному пользователю не присвоен идентификатор")
	}

	actualUser, err := repository.GetUserByID(ctx, createdUser.ID)
	if err != nil {
		t.Fatalf("не удалось получить пользователя: %v", err)
	}
	if actualUser != createdUser {
		t.Errorf("получен пользователь %+v, ожидался %+v", actualUser, createdUser)
	}

	users, err := repository.ListUsers(ctx)
	if err != nil {
		t.Fatalf("не удалось получить список пользователей: %v", err)
	}
	if len(users) != 1 || users[0] != createdUser {
		t.Errorf("список пользователей = %+v, ожидался [%+v]", users, createdUser)
	}

	updatedUserData := models.User{Name: "Анна Петрова", Email: "anna.petrova@example.com"}
	updatedUser, err := repository.UpdateUser(ctx, createdUser.ID, updatedUserData)
	if err != nil {
		t.Fatalf("не удалось обновить пользователя: %v", err)
	}
	updatedUserData.ID = createdUser.ID
	if updatedUser != updatedUserData {
		t.Errorf("обновлён пользователь %+v, ожидался %+v", updatedUser, updatedUserData)
	}

	if err := repository.DeleteUser(ctx, createdUser.ID); err != nil {
		t.Fatalf("не удалось удалить пользователя: %v", err)
	}
	_, err = repository.GetUserByID(ctx, createdUser.ID)
	if !errors.Is(err, models.ErrUserNotFound) {
		t.Errorf("ошибка получения удалённого пользователя = %v, ожидалась ErrUserNotFound", err)
	}
}

// TestSQLiteUserRepositoryPersistsDataAfterReopening проверяет сохранность записей после повторного открытия файла базы.
func TestSQLiteUserRepositoryPersistsDataAfterReopening(t *testing.T) {
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "users.sqlite")
	firstRepository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(databasePath))
	if err != nil {
		t.Fatalf("не удалось открыть базу данных: %v", err)
	}

	want := models.User{Name: "Иван Сидоров", Email: "ivan.sidorov@example.com"}
	want, err = firstRepository.CreateUser(ctx, want)
	if err != nil {
		_ = firstRepository.Close()
		t.Fatalf("не удалось сохранить пользователя: %v", err)
	}
	if err := firstRepository.Close(); err != nil {
		t.Fatalf("не удалось закрыть базу данных: %v", err)
	}

	secondRepository, err := repositories.OpenSQLiteUserRepository(ctx, testSQLiteConfig(databasePath))
	if err != nil {
		t.Fatalf("не удалось повторно открыть базу данных: %v", err)
	}
	defer secondRepository.Close()

	got, err := secondRepository.GetUserByID(ctx, want.ID)
	if err != nil {
		t.Fatalf("не удалось прочитать сохранённого пользователя: %v", err)
	}
	if got != want {
		t.Errorf("после повторного открытия получен пользователь %+v, ожидался %+v", got, want)
	}
}

func testSQLiteConfig(databasePath string) repositories.SQLiteConfig {
	return repositories.SQLiteConfig{
		Path:                    databasePath,
		BusyTimeoutMilliseconds: 5000,
		JournalMode:             "WAL",
		MaxOpenConnections:      8,
	}
}
