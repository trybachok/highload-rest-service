package repositories

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"highload-rest-service/models"

	"github.com/redis/go-redis/v9"
)

func TestCachedUserRepository(t *testing.T) {
	address := os.Getenv("TEST_REDIS_ADDR")
	if address == "" {
		t.Skip("задайте TEST_REDIS_ADDR для проверки с Redis")
	}
	ctx := t.Context()
	client := redis.NewClient(&redis.Options{Addr: address, MaxRetries: -1, DialerRetries: 1})
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	storage, err := OpenSQLiteUserRepository(ctx, SQLiteConfig{
		Path:                    filepath.Join(t.TempDir(), "users.sqlite"),
		BusyTimeoutMilliseconds: 1000,
		JournalMode:             "WAL",
		MaxOpenConnections:      2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })
	cached := NewCachedUserRepository(storage, client, 51)
	t.Cleanup(cached.Stop)
	checkPage := func(afterID, limit int, want []models.User) {
		t.Helper()
		got, err := cached.ListUsers(ctx, afterID, limit)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("страница after_id=%d limit=%d: %v, ошибка %v, ожидалось %v", afterID, limit, got, err, want)
		}
	}
	waitForFirstPage := func(want string) {
		t.Helper()
		key := fmt.Sprintf("%s:%d:0:51", cached.keyPrefix, cached.generation.Load())
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if data, err := client.Get(ctx, key).Result(); err == nil {
				if data != want {
					t.Fatalf("первая страница в Redis: %s, ожидалось %s", data, want)
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("горутине не удалось заполнить первую страницу")
	}

	empty := []models.User{}
	checkPage(0, 1, empty)
	user, err := cached.CreateUser(ctx, models.User{Name: "Anna", Email: "anna@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	waitForFirstPage(fmt.Sprintf(`[{"id":%d,"name":"Anna","email":"anna@example.com"}]`, user.ID))
	checkPage(0, 1, []models.User{user})
	checkPage(user.ID, 1, empty)

	user.Name = "Maria"
	user, err = cached.UpdateUser(ctx, user.ID, user)
	if err != nil {
		t.Fatal(err)
	}
	waitForFirstPage(fmt.Sprintf(`[{"id":%d,"name":"Maria","email":"anna@example.com"}]`, user.ID))
	checkPage(0, 1, []models.User{user})

	if err := cached.DeleteUser(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	waitForFirstPage("[]")
	checkPage(0, 1, empty)

	unavailable := redis.NewClient(&redis.Options{Addr: address})
	if err := unavailable.Close(); err != nil {
		t.Fatal(err)
	}
	fallback := NewCachedUserRepository(storage, unavailable, 51)
	t.Cleanup(fallback.Stop)
	if users, err := fallback.ListUsers(ctx, 0, 1); err != nil || !reflect.DeepEqual(users, empty) {
		t.Fatalf("чтение из SQLite при отказе кеша: %v, ошибка %v", users, err)
	}

	// Предварительно заполненная страница остаётся доступной из Redis при отказе SQLite.
	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}
	checkPage(0, 1, empty)
	if _, err := cached.ListUsers(ctx, 0, 7); err == nil {
		t.Fatal("пропуск кеша должен вернуть ошибку SQLite")
	}
}
