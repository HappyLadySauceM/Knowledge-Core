package domain

import (
	"errors"
	"testing"
	"time"
)

func TestDeliveryGenerationAndExpiry(t *testing.T) {
	now := time.Now()
	d, e := RestoreDelivery(DeliverySnapshot{ID: "test", State: Pending, AvailableAt: now, ExpiresAt: now.Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	if e := d.Claim(now, time.Minute); e != nil {
		t.Fatal(e)
	}
	if e := d.Claim(now.Add(time.Second), time.Minute); !errors.Is(e, ErrLeaseLost) {
		t.Fatal("live lease reclaimed")
	}
	if e := d.Claim(now.Add(time.Minute), time.Minute); e != nil {
		t.Fatal(e)
	}
	if e := d.Complete(1, now.Add(time.Minute)); !errors.Is(e, ErrLeaseLost) {
		t.Fatal("stale generation acknowledged")
	}
	if e := d.Retry(2, now.Add(time.Minute), time.Hour); e != nil {
		t.Fatal(e)
	}
	if d.Snapshot().State != Failed {
		t.Fatal("retry beyond expiry was scheduled")
	}
}
func TestDeliverySnapshotDoesNotMutateLease(t *testing.T) {
	now := time.Now()
	until := now.Add(time.Minute)
	d, e := RestoreDelivery(DeliverySnapshot{ID: "test", State: Sending, Attempts: 1, AvailableAt: now, ExpiresAt: now.Add(time.Hour), LockedUntil: &until})
	if e != nil {
		t.Fatal(e)
	}
	v := d.Snapshot()
	*v.LockedUntil = now.Add(-time.Minute)
	if e := d.Complete(1, now); e != nil {
		t.Fatal("snapshot altered lease")
	}
}

func TestExhaustedPendingDeliveryExpiresWithoutWaitingForDeadline(t *testing.T) {
	now := time.Now().UTC()
	delivery, err := RestoreDelivery(DeliverySnapshot{ID: "test", State: Pending, Attempts: MaxDeliveryAttempts, AvailableAt: now, ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := delivery.Expire(now); err != nil || delivery.Snapshot().State != Failed {
		t.Fatal("exhausted pending delivery remained pending", err)
	}
}
