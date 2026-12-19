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
	build := Build{Version: "1.2.3", Commit: "abc1234", BuiltAt: "2026-12-20T09:30:00Z"}
	up := NewService(testkit.NewDB(t), build).Health(context.Background())
	if !up.DatabaseUp || up.Build != build {
		t.Fatalf("got %+v", up)
	}
	if v := healthView(up); v.Status != "ok" || v.Database != "ok" || v.Version != "1.2.3" || v.Sha != "abc1234" || v.BuiltAt != build.BuiltAt {
		t.Fatalf("view %+v", v)
	}

	down := NewService(downDB{}, build).Health(context.Background())
	if down.DatabaseUp {
		t.Fatal("a failing ping reported up")
	}
	if v := healthView(down); v.Status != "degraded" || v.Database != "down" {
		t.Fatalf("view %+v", v)
	}
}
