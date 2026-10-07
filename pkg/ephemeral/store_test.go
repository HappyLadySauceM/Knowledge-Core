package ephemeral

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryAtomicConsumptionAndBounds(t *testing.T) {
	ctx := context.Background()
	store := NewMemory(2)
	if err := store.Set(ctx, "oauth", "secret", time.Minute); err != nil {
		t.Fatal(err)
	}
	var winners atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			_, err := store.Take(ctx, "oauth")
			if err == nil {
				winners.Add(1)
			} else if !errors.Is(err, ErrMissing) {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if winners.Load() != 1 {
		t.Fatal(winners.Load())
	}
	rules := []Counter{{Key: "ip", Limit: 10, Window: time.Minute}, {Key: "account", Limit: 1, Window: time.Minute}}
	ok, err := store.Allow(ctx, rules)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = store.Allow(ctx, rules)
	if err != nil || ok {
		t.Fatal(ok, err)
	}
	if err = store.Set(ctx, "extra", "value", time.Minute); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = store.Take(canceled, "ip"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	store.Close()
	if err = store.Ping(ctx); err == nil {
		t.Fatal("closed store accepted ping")
	}
}

func TestExpiredEntriesDoNotExhaustCapacity(t *testing.T) {
	store := NewMemory(1)
	store.entries["expired"] = entry{expires: time.Now().Add(-time.Second)}
	if err := store.Set(context.Background(), "new", "value", time.Minute); err != nil {
		t.Fatal(err)
	}
	value, err := store.Take(context.Background(), "new")
	if err != nil || value != "value" {
		t.Fatal(value, err)
	}
}
