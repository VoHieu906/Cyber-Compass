package system

import (
	"context"
	"errors"
	"testing"

	"cybercompass/testkit"
)

type downDB struct{}

func (downDB) PingContext(context.Context) error { return errors.New("connection refused") }

func TestHealthReportsTheDatabase(t *testing.T) {
	up := NewService(testkit.NewDB(t), "1.2.3").Health(context.Background())
	if !up.DatabaseUp || up.Version != "1.2.3" {
		t.Fatalf("got %+v", up)
	}
	if v := healthView(up); v.Status != "ok" || v.Database != "ok" {
		t.Fatalf("view %+v", v)
	}

	down := NewService(downDB{}, "1.2.3").Health(context.Background())
	if down.DatabaseUp {
		t.Fatal("a failing ping reported up")
	}
	if v := healthView(down); v.Status != "degraded" || v.Database != "down" {
		t.Fatalf("view %+v", v)
	}
}
