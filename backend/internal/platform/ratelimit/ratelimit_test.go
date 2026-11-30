package ratelimit

import (
	"context"
	"testing"
	"time"

	"cybercompass/testkit"
)

func TestMemoryRefillsAndSweeps(t *testing.T) {
	m := NewMemory()
	now := time.Now()
	m.now = func() time.Time { return now }
	for i := range 3 {
		if ok, _ := m.Allow("k", 3); !ok {
			t.Fatalf("request %d refused", i+1)
		}
	}
	ok, retry := m.Allow("k", 3)
	if ok || retry <= 0 || retry > 21*time.Second {
		t.Fatalf("the fourth is refused with a wait of one token (20s): %v %v", ok, retry)
	}
	if ok, _ := m.Allow("other", 3); !ok {
		t.Fatal("keys are independent")
	}
	now = now.Add(21 * time.Second)
	if ok, _ := m.Allow("k", 3); !ok {
		t.Fatal("a token comes back after 20 seconds")
	}
	now = now.Add(time.Hour)
	m.Allow("trigger", 3)
	if len(m.entries) != 1 {
		t.Fatalf("idle keys are swept: %d left", len(m.entries))
	}
}

func TestWindowCountsAcrossHandlesAndResets(t *testing.T) {
	db := testkit.NewDB(t)
	a, b := Window{DB: db}, Window{DB: db} // two instances share the table
	ctx := context.Background()

	for i := range 3 {
		ok, _, err := a.Hit(ctx, "w1", 3, 2*time.Second)
		if err != nil || !ok {
			t.Fatalf("hit %d: %v %v", i+1, ok, err)
		}
	}
	ok, retry, err := b.Hit(ctx, "w1", 3, 2*time.Second)
	if err != nil || ok || retry <= 0 || retry > 2*time.Second {
		t.Fatalf("the fourth hit, from the other instance, is over the limit: %v %v %v", ok, retry, err)
	}
	if hits, _, _ := a.Count(ctx, "w1"); hits != 4 {
		t.Fatalf("count %d", hits)
	}

	time.Sleep(2100 * time.Millisecond)
	if hits, _, _ := a.Count(ctx, "w1"); hits != 0 {
		t.Fatalf("an ended window counts nothing: %d", hits)
	}
	if ok, _, _ := a.Hit(ctx, "w1", 3, 2*time.Second); !ok {
		t.Fatal("a new window starts after the old one ended")
	}
	if hits, _, _ := a.Count(ctx, "w1"); hits != 1 {
		t.Fatalf("the new window starts at one: %d", hits)
	}

	if err := a.Clear(ctx, "w1"); err != nil {
		t.Fatal(err)
	}
	if hits, _, _ := a.Count(ctx, "w1"); hits != 0 {
		t.Fatal("cleared")
	}
	_, _, _ = a.Hit(ctx, "old", 1, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if n, err := a.Prune(ctx); err != nil || n < 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
}

func TestEveryNamedPolicyIsKnown(t *testing.T) {
	for _, name := range []string{"login", "register", "password", "admin", "uploads", "lab-actions", "search", "exercise-attempts"} {
		if !Known(name) {
			t.Errorf("%s", name)
		}
	}
	if Known("nope") {
		t.Error("unknown")
	}
}
