package events

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type started struct{ ID int }
type other struct{}

func TestListenersGetTheirTypeInOrderAndFailuresDoNotStopTheRest(t *testing.T) {
	b := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	var got []string
	On(b, func(_ context.Context, e started) error { got = append(got, "first"); return errors.New("boom") })
	On(b, func(_ context.Context, e started) error { panic("listener bug") })
	On(b, func(_ context.Context, e started) error { got = append(got, "second"); return nil })
	On(b, func(context.Context, other) error { got = append(got, "other"); return nil })
	b.Publish(context.Background(), started{ID: 1})
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("%v", got)
	}
	var nilBus *Bus
	nilBus.Publish(context.Background(), started{}) // no listeners wired: nothing happens
}
