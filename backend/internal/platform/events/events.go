// Package events is the in-process bus for domain events (ARCHITECTURE D33, go-migration-plan
// D.2). A module publishes an event after its transaction commits; listeners, registered by the
// composition root, run in the same request, in registration order. A listener's error is logged,
// never returned to the publisher: the action itself has already happened. Event payloads are
// plain structs in internal/shared/events.
package events

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"sync"
)

// Bus delivers each published event to the listeners of its type.
type Bus struct {
	mu        sync.RWMutex
	listeners map[reflect.Type][]func(context.Context, any) error
	Logger    *slog.Logger
}

// New returns an empty bus that logs listener failures to logger.
func New(logger *slog.Logger) *Bus {
	return &Bus{listeners: map[reflect.Type][]func(context.Context, any) error{}, Logger: logger}
}

// On registers a listener for events of type T.
func On[T any](b *Bus, listener func(context.Context, T) error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := reflect.TypeFor[T]()
	b.listeners[t] = append(b.listeners[t], func(ctx context.Context, e any) error { return listener(ctx, e.(T)) })
}

// Publish runs every listener of the event's type. Call it after the commit.
func (b *Bus) Publish(ctx context.Context, event any) {
	if b == nil {
		return
	}
	b.mu.RLock()
	ls := b.listeners[reflect.TypeOf(event)]
	b.mu.RUnlock()
	for _, l := range ls {
		if err := run(ctx, l, event); err != nil && b.Logger != nil {
			b.Logger.Error("event listener failed", "event", reflect.TypeOf(event).String(), "error", err)
		}
	}
}

// run calls one listener; a panic is its failure, never the publisher's (the action has happened).
func run(ctx context.Context, l func(context.Context, any) error, event any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("listener panicked: %v", r)
		}
	}()
	return l(ctx, event)
}
