package events

import (
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

func TestLimitTruncates(t *testing.T) {
	src := make(chan domain.Event, 5)
	for i := 0; i < 5; i++ {
		src <- &chanEvent{}
	}
	close(src)

	var got int
	for range Limit(src, 2) {
		got++
	}
	if got != 2 {
		t.Fatalf("got %d events, want 2", got)
	}
}

func TestLimitDisabledWhenZero(t *testing.T) {
	src := make(chan domain.Event)
	if Limit(src, 0) != src {
		t.Fatal("limit 0 should return the source channel unchanged")
	}
}

func TestLimitSourceClosedEarly(t *testing.T) {
	src := make(chan domain.Event)
	go func() {
		src <- &chanEvent{}
		close(src)
	}()

	done := make(chan int)
	go func() {
		var got int
		for range Limit(src, 100) {
			got++
		}
		done <- got
	}()

	select {
	case got := <-done:
		if got != 1 {
			t.Fatalf("got %d events, want 1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("limit did not finish after source closed")
	}
}
