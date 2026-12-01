package schedule

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestATaskRunsOncePerPeriodAndAFailureDoesNotStopTheOthers(t *testing.T) {
	var mu sync.Mutex
	clock := time.Date(2026, 12, 1, 10, 59, 50, 0, time.UTC)
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	set := func(c time.Time) { mu.Lock(); clock = c; mu.Unlock() }
	var hourly, minutely int
	ctx, cancel := context.WithCancel(context.Background())
	s := &Scheduler{Tick: time.Millisecond, Now: now, Tasks: []Task{
		{Name: "bad", Every: time.Hour, Run: func(context.Context) error { hourly++; return errors.New("boom") }},
		{Name: "panics", Every: time.Hour, Run: func(context.Context) error { panic("x") }},
		{Name: "minute", Every: time.Minute, Run: func(context.Context) error { minutely++; return nil }},
	}}
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	wait := func() { time.Sleep(40 * time.Millisecond) }
	wait()
	mu.Lock()
	if hourly != 1 || minutely != 1 {
		t.Fatalf("every task runs once at start: %d %d", hourly, minutely)
	}
	mu.Unlock()
	set(time.Date(2026, 12, 1, 11, 0, 5, 0, time.UTC)) // a new hour and a new minute
	wait()
	set(time.Date(2026, 12, 1, 11, 0, 30, 0, time.UTC)) // the same hour and minute
	wait()
	set(time.Date(2026, 12, 1, 11, 1, 1, 0, time.UTC)) // a new minute only
	wait()
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if hourly != 2 || minutely != 3 {
		t.Fatalf("hourly %d, minutely %d", hourly, minutely)
	}
}
