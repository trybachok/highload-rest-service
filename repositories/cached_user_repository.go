package repositories

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"highload-rest-service/models"

	"github.com/redis/go-redis/v9"
)

const userPageTTL = time.Minute

// CachedUserRepository кеширует страницы списка для одного процесса приложения.
type CachedUserRepository struct {
	UserRepository
	client     *redis.Client
	keyPrefix  string
	generation atomic.Uint64
	refresh    chan struct{}
	cancel     context.CancelFunc
	done       chan struct{}
}

// NewCachedUserRepository запускает фоновое заполнение первой страницы после изменений.
func NewCachedUserRepository(repository UserRepository, client *redis.Client, firstPageLimit int) *CachedUserRepository {
	ctx, cancel := context.WithCancel(context.Background())
	cached := &CachedUserRepository{
		UserRepository: repository,
		client:         client,
		keyPrefix:      "highload:users:" + rand.Text(),
		refresh:        make(chan struct{}, 1),
		cancel:         cancel,
		done:           make(chan struct{}),
	}
	go func() {
		defer close(cached.done)
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case <-cached.refresh:
				refreshCtx, cancelRefresh := context.WithTimeout(ctx, time.Second)
				_, _ = cached.ListUsers(refreshCtx, 0, firstPageLimit)
				cancelRefresh()
			}
		}
	}()
	return cached
}

func (repository *CachedUserRepository) ListUsers(ctx context.Context, afterID, limit int) ([]models.User, error) {
	// Снимок версии берётся до чтения SQLite. Запоздалый результат попадёт только в старый ключ.
	key := fmt.Sprintf("%s:%d:%d:%d", repository.keyPrefix, repository.generation.Load(), afterID, limit)
	data, cacheErr := repository.client.Get(ctx, key).Bytes()
	if cacheErr == nil {
		var users []models.User
		if err := json.Unmarshal(data, &users); err == nil && users != nil {
			return users, nil
		}
	}

	users, err := repository.UserRepository.ListUsers(ctx, afterID, limit)
	if err != nil {
		return nil, err
	}
	if cacheErr == nil || errors.Is(cacheErr, redis.Nil) {
		if data, err := json.Marshal(users); err == nil {
			_ = repository.client.Set(ctx, key, data, userPageTTL).Err()
		}
	}
	return users, nil
}

func (repository *CachedUserRepository) CreateUser(ctx context.Context, user models.User) (models.User, error) {
	created, err := repository.UserRepository.CreateUser(ctx, user)
	if err == nil {
		repository.invalidateList()
	}
	return created, err
}

func (repository *CachedUserRepository) UpdateUser(ctx context.Context, userID int, user models.User) (models.User, error) {
	updated, err := repository.UserRepository.UpdateUser(ctx, userID, user)
	if err == nil {
		repository.invalidateList()
	}
	return updated, err
}

func (repository *CachedUserRepository) DeleteUser(ctx context.Context, userID int) error {
	err := repository.UserRepository.DeleteUser(ctx, userID)
	if err == nil {
		repository.invalidateList()
	}
	return err
}

func (repository *CachedUserRepository) invalidateList() {
	repository.generation.Add(1)
	select {
	case repository.refresh <- struct{}{}:
	default:
		// Воркер возьмёт актуальную версию при обработке ожидающего сигнала.
	}
}

// Stop останавливает фоновое заполнение до закрытия Redis и SQLite.
func (repository *CachedUserRepository) Stop() {
	repository.cancel()
	<-repository.done
}
