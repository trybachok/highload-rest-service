package services

import (
	"context"
	"sync"
	"sync/atomic"
)

type backgroundQueue[T any] struct {
	events  chan T
	done    chan struct{}
	mutex   sync.RWMutex
	closed  bool
	dropped atomic.Uint64
	onDrop  func()
}

func newBackgroundQueue[T any](capacity int, handle func(T), onDrop func()) *backgroundQueue[T] {
	queue := &backgroundQueue[T]{events: make(chan T, capacity), done: make(chan struct{}), onDrop: onDrop}
	go func() {
		defer close(queue.done)
		for event := range queue.events {
			handle(event)
		}
	}()
	return queue
}

func (queue *backgroundQueue[T]) enqueue(event T) {
	queue.mutex.RLock()
	if queue.closed {
		queue.mutex.RUnlock()
		return
	}

	select {
	case queue.events <- event:
		queue.mutex.RUnlock()
		return
	default:
		queue.dropped.Add(1)
		queue.mutex.RUnlock()
	}
	if queue.onDrop != nil {
		queue.onDrop()
	}
}

func (queue *backgroundQueue[T]) shutdown(ctx context.Context) error {
	queue.mutex.Lock()
	if !queue.closed {
		queue.closed = true
		close(queue.events)
	}
	queue.mutex.Unlock()

	select {
	case <-queue.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
